import json
import os
import queue
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import shutil
import subprocess
import tempfile
import textwrap
import unittest

ROOT = Path(__file__).resolve().parents[1]
PAD = " " * 512


def request(command, args=None, options=None):
    merged = {"target": "macOS-universal", "cwd": str(ROOT), "profile": str(ROOT)}
    merged.update(options or {})
    return json.dumps({"padding": PAD, "protocol": 1, "id": "test", "command": command,
                       "args": args or {}, "options": merged},
                      separators=(",", ":")) + "\n"


class CLITests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.scratch = tempfile.TemporaryDirectory(prefix=".cli-test ")
        cls.addClassCleanup(cls.scratch.cleanup)
        root = Path(cls.scratch.name)
        cls.executable = root / "firebase-agent"
        env = os.environ.copy()
        env.update(CGO_ENABLED="0", GOTOOLCHAIN="local", GOPROXY="off", GOSUMDB="off")
        subprocess.run(["go", "build", "-tags", "testhooks", "-o", str(cls.executable), "."],
                       cwd=ROOT / "cli", env=env, check=True)
        fake_source = root / "fake_firebase.go"
        fake_source.write_text(textwrap.dedent("""\
            package main

            import (
                "encoding/json"
                "fmt"
                "os"
                "time"
            )

            func emit(value any) {
                _ = json.NewEncoder(os.Stdout).Encode(value)
            }

            func main() {
                args := os.Args[1:]
                command := ""
                if len(args) > 0 {
                    command = args[0]
                }
                switch command {
                case "--version":
                    fmt.Println("16.0.1")
                case "functions:log":
                    time.Sleep(2 * time.Second)
                case "functions:list":
                    emit(map[string]any{"status": "error", "error": "not authorized"})
                    fmt.Fprintln(os.Stderr, "Authorization: Bearer secret-token-value")
                    os.Exit(1)
                case "projects:list":
                    emit(map[string]any{"status": "success", "result": []any{
                        map[string]any{"projectId": "demo-project", "displayName": "Demo"},
                    }})
                case "database:set":
                    path := ""
                    if len(args) > 1 {
                        path = args[1]
                    }
                    emit(map[string]any{"status": "success", "result": map[string]any{
                        "done": true, "path": path,
                    }})
                default:
                    emit(map[string]any{"status": "success", "result": map[string]any{
                        "command": command,
                    }})
                }
                fmt.Fprintln(os.Stderr, "Authorization: Bearer secret-token-value")
            }
            """))
        cls.fake = root / ("fake-firebase.exe" if os.name == "nt" else "fake-firebase")
        subprocess.run(["go", "build", "-o", str(cls.fake), str(fake_source)],
                       cwd=root, env=env, check=True)
        cls.fake.chmod(0o755)
        shutil.copy2(cls.executable, root / "firebase-agent-sidecar")
        shutil.copy2(cls.fake, root / "firebase")

    def run_cli(self, arguments, stdin="", **env):
        environment = os.environ.copy()
        environment["FIREBASE_AGENT_TEST_UPSTREAM"] = str(self.fake)
        environment["FIREBASE_AGENT_TEST_SKIP_HASH"] = "1"
        environment.update(env)
        return subprocess.run([str(self.executable), *arguments], input=stdin.encode(),
                              capture_output=True, env=environment, timeout=30)

    def test_version_and_inspect(self):
        result = self.run_cli(["--version"])
        self.assertEqual(result.returncode, 0)
        self.assertEqual(json.loads(result.stdout), {"protocol": 1, "version": "21.0.2"})
        result = self.run_cli(["inspect", "--text", "世界"])
        self.assertEqual(json.loads(result.stdout), {"protocol": 1, "text": "世界"})

    def test_contract_vectors(self):
        sys_path = str(ROOT / "scripts")
        import sys
        if sys_path not in sys.path:
            sys.path.insert(0, sys_path)
        from build_cli import smoke_test
        version = json.loads((ROOT / "package.json").read_text(encoding="utf-8"))["version"]
        smoke_test(self.executable, version, ROOT / "tests/cli-contract.json")

    def test_finite_command_success_and_redaction(self):
        result = self.run_cli(["exec"], request("projects.list", options={"target": "macOS-universal", "project": "demo-project"}))
        self.assertEqual(result.returncode, 0, result.stderr)
        payload = json.loads(result.stdout)
        self.assertTrue(payload["ok"])
        self.assertNotIn("secret-token-value", payload["stderr"])

    def test_upstream_error_and_argument_validation(self):
        result = self.run_cli(["exec"], request("projects.list"))
        self.assertTrue(json.loads(result.stdout)["ok"])
        payload = json.loads(self.run_cli(["exec"], request("not.a.command")).stdout)
        self.assertFalse(payload["ok"])
        self.assertEqual(payload["error"]["code"], "invalid_arguments")
        payload = json.loads(self.run_cli(["exec"], request("database.set", {"path": "/"} , {"target": "macOS-universal", "project": "x"})).stdout)
        self.assertFalse(payload["ok"])
        self.assertEqual(payload["error"]["code"], "invalid_arguments")
        malformed = self.run_cli(["exec"], "not-json")
        self.assertEqual(malformed.returncode, 2)
        self.assertIn("invalid_arguments", malformed.stderr.decode())

    def test_timeout_and_upstream_error(self):
        payload = json.loads(self.run_cli(["exec"], request("functions.log", {"only": ["slow"]}, {"timeoutMs": 1000, "project": "demo-project"})).stdout)
        self.assertFalse(payload["ok"])
        self.assertEqual(payload["error"]["code"], "timeout")
        payload = json.loads(self.run_cli(["exec"], request("functions.list", options={"project": "demo-project"})).stdout)
        self.assertFalse(payload["ok"])
        self.assertEqual(payload["error"]["code"], "auth_failed")

    def test_realtime_serve_materializes_and_stops(self):
        connected = threading.Event()
        release = threading.Event()

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                self.server.seen_paths.append(self.path)
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Cache-Control", "no-cache")
                self.end_headers()
                self.wfile.write(b": connected\n\n")
                self.wfile.write(b'event: put\ndata: {"path":"/","data":{"ready":true}}\n\n')
                self.wfile.flush()
                connected.set()
                release.wait(10)

        shutil.copy2(self.fake, self.executable.parent / ("firebase.exe" if os.name == "nt" else "firebase"))
        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        server.seen_paths = []
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        process = subprocess.Popen(
            [str(self.executable), "serve"], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
            stderr=subprocess.PIPE, env={**os.environ, "FIREBASE_AGENT_TEST_UPSTREAM": str(self.fake),
                                        "FIREBASE_AGENT_TEST_SKIP_HASH": "1"})
        frames = queue.Queue()

        def read_stdout():
            for line in process.stdout:
                try:
                    frames.put(json.loads(line))
                except json.JSONDecodeError:
                    frames.put({"_malformed": line.decode("utf-8", "replace")})

        reader = threading.Thread(target=read_stdout, daemon=True)
        reader.start()
        try:
            def send(seq, kind, **fields):
                frame = {"padding": PAD, "protocol": 1, "seq": seq, "kind": kind}
                frame.update(fields)
                process.stdin.write((json.dumps(frame) + "\n").encode())
                process.stdin.flush()

            def next_matching(predicate, timeout=10):
                import time
                deadline = time.monotonic() + timeout
                seen = []
                while time.monotonic() < deadline:
                    try:
                        frame = frames.get(timeout=max(0.05, deadline - time.monotonic()))
                    except queue.Empty:
                        break
                    seen.append(frame)
                    if predicate(frame):
                        return frame, seen
                self.fail(f"no matching realtime frame in {seen!r}")

            send(1, "hello", profile=str(Path(self.scratch.name)), maxFrameBytes=1 << 20,
                 debug=False)
            ready, _ = next_matching(lambda frame: frame.get("kind") == "ready")
            self.assertEqual(ready["protocol"], 1)
            send(2, "subscribe", subscription="rooms",
                 databaseURL=f"http://127.0.0.1:{server.server_port}", path="/rooms",
                 auth={"kind": "none"}, materialize=True, allowEmulator=True,
                 reconnect={"maxAttempts": 0, "baseDelayMs": 100, "maxDelayMs": 1000})
            event, event_frames = next_matching(
                lambda frame: frame.get("kind") == "event" and frame.get("event") == "put")
            self.assertTrue(event["resync"])
            self.assertEqual(event["path"], "/")
            self.assertEqual(event["value"], {"ready": True})
            self.assertTrue(connected.is_set())
            self.assertIn("/rooms.json", server.seen_paths)
            self.assertTrue(any(frame.get("state") == "running" for frame in event_frames))
            send(3, "stop")
            process.stdin.close()
            self.assertEqual(process.wait(timeout=10), 0)
        finally:
            release.set()
            server.shutdown()
            server.server_close()
            if process.poll() is None:
                process.kill()
                process.wait(timeout=5)
            if process.stdout is not None:
                process.stdout.close()
            if process.stderr is not None:
                process.stderr.close()

    def test_sidecar_hash_mismatch_is_real_failure(self):
        # No test hook: the sidecar copy verifies the pinned hash and must reject the fake binary.
        environment = os.environ.copy()
        environment.pop("FIREBASE_AGENT_TEST_UPSTREAM", None)
        environment.pop("FIREBASE_AGENT_TEST_SKIP_HASH", None)
        result = subprocess.run([str(self.executable.parent / "firebase-agent-sidecar"), "exec"],
                                input=request("projects.list").encode(), capture_output=True,
                                env=environment, timeout=30)
        payload = json.loads(result.stdout)
        self.assertFalse(payload["ok"])
        self.assertEqual(payload["error"]["code"], "asset_mismatch")


if __name__ == "__main__":
    unittest.main()

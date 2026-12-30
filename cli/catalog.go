package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type commandSpec struct {
	ID             string `json:"id"`
	Method         string `json:"method"`
	Phase          string `json:"phase"`
	TimeoutMs      int    `json:"timeoutMs"`
	Class          string `json:"class"`
	OutputKind     string `json:"outputKind"`
	Sensitive      bool   `json:"sensitive"`
	Destructive    bool   `json:"destructive"`
	ProjectScoped  bool   `json:"projectScoped"`
	Stdin          string `json:"stdin"`
	Upstream       []string `json:"upstream"`
}

var catalog = map[string]commandSpec{
	"tools.version":          {ID: "tools.version", Method: "Tools.version", Phase: "0.1.0", TimeoutMs: 5000, Class: "read", OutputKind: "json"},
	"tools.verify":           {ID: "tools.verify", Method: "Tools.verify", Phase: "0.1.0", TimeoutMs: 15000, Class: "read", OutputKind: "text", Upstream: []string{"--version"}},
	"projects.list":          {ID: "projects.list", Method: "Projects.list", Phase: "0.1.0", TimeoutMs: 30000, Class: "read", OutputKind: "json", ProjectScoped: false, Stdin: "none", Upstream: []string{"projects:list"}},
	"apps.list":              {ID: "apps.list", Method: "Apps.list", Phase: "0.1.0", TimeoutMs: 30000, Class: "read", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"apps:list"}},
	"apps.sdkconfig":         {ID: "apps.sdkconfig", Method: "Apps.sdkConfig", Phase: "0.1.0", TimeoutMs: 30000, Class: "sensitive-read", OutputKind: "text", Sensitive: true, ProjectScoped: true, Stdin: "none", Upstream: []string{"apps:sdkconfig"}},
	"database.get":           {ID: "database.get", Method: "Database.get", Phase: "0.1.0", TimeoutMs: 30000, Class: "sensitive-read", OutputKind: "json", Sensitive: true, ProjectScoped: true, Stdin: "none", Upstream: []string{"database:get"}},
	"database.set":           {ID: "database.set", Method: "Database.set", Phase: "0.1.0", TimeoutMs: 60000, Class: "destructive-write", OutputKind: "json", Sensitive: true, Destructive: true, ProjectScoped: true, Stdin: "json", Upstream: []string{"database:set"}},
	"database.push":          {ID: "database.push", Method: "Database.push", Phase: "0.1.0", TimeoutMs: 60000, Class: "write", OutputKind: "json", ProjectScoped: true, Stdin: "json", Upstream: []string{"database:push"}},
	"database.update":        {ID: "database.update", Method: "Database.update", Phase: "0.1.0", TimeoutMs: 60000, Class: "destructive-write", OutputKind: "json", Sensitive: true, Destructive: true, ProjectScoped: true, Stdin: "jsonObject", Upstream: []string{"database:update"}},
	"database.remove":        {ID: "database.remove", Method: "Database.remove", Phase: "0.1.0", TimeoutMs: 60000, Class: "destructive-write", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"database:remove"}},
	"database.instances.list": {ID: "database.instances.list", Method: "Database.instancesList", Phase: "0.1.0", TimeoutMs: 30000, Class: "read", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"database:instances:list"}},
	"database.settings.get":  {ID: "database.settings.get", Method: "Database.settingsGet", Phase: "0.1.0", TimeoutMs: 30000, Class: "read", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"database:settings:get"}},
	"database.settings.set":  {ID: "database.settings.set", Method: "Database.settingsSet", Phase: "0.1.0", TimeoutMs: 60000, Class: "destructive-write", OutputKind: "json", Destructive: true, ProjectScoped: true, Stdin: "none", Upstream: []string{"database:settings:set"}},
	"firestore.indexes":      {ID: "firestore.indexes", Method: "Firestore.indexes", Phase: "0.2.0", TimeoutMs: 60000, Class: "read", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"firestore:indexes"}},
	"functions.list":         {ID: "functions.list", Method: "Functions.list", Phase: "0.2.0", TimeoutMs: 60000, Class: "read", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"functions:list"}},
	"functions.log":          {ID: "functions.log", Method: "Functions.log", Phase: "0.2.0", TimeoutMs: 60000, Class: "sensitive-read", OutputKind: "text", Sensitive: true, ProjectScoped: true, Stdin: "none", Upstream: []string{"functions:log"}},
	"remoteconfig.get":       {ID: "remoteconfig.get", Method: "RemoteConfig.get", Phase: "0.2.0", TimeoutMs: 30000, Class: "sensitive-read", OutputKind: "json", Sensitive: true, ProjectScoped: true, Stdin: "none", Upstream: []string{"remoteconfig:get"}},
	"remoteconfig.versions.list": {ID: "remoteconfig.versions.list", Method: "RemoteConfig.versionsList", Phase: "0.2.0", TimeoutMs: 30000, Class: "read", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"remoteconfig:versions:list"}},
	"remoteconfig.rollback":  {ID: "remoteconfig.rollback", Method: "RemoteConfig.rollback", Phase: "0.3.0", TimeoutMs: 60000, Class: "destructive-write", OutputKind: "json", Sensitive: true, Destructive: true, ProjectScoped: true, Stdin: "none", Upstream: []string{"remoteconfig:rollback"}},
	"extensions.list":        {ID: "extensions.list", Method: "Extensions.list", Phase: "0.2.0", TimeoutMs: 60000, Class: "read", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"ext:list"}},
	"extensions.info":        {ID: "extensions.info", Method: "Extensions.info", Phase: "0.2.0", TimeoutMs: 30000, Class: "read", OutputKind: "json", ProjectScoped: true, Stdin: "none", Upstream: []string{"ext:info"}},
	"auth.export":            {ID: "auth.export", Method: "Auth.export", Phase: "0.2.0", TimeoutMs: 300000, Class: "sensitive-destructive", OutputKind: "json", Sensitive: true, Destructive: true, ProjectScoped: true, Stdin: "none", Upstream: []string{"auth:export"}},
}

func catalogIDs(phaseLimit string) []string {
	var ids []string
	for id, spec := range catalog {
		if phaseLimit == "" || spec.Phase <= phaseLimit {
			ids = append(ids, id)
		}
	}
	return ids
}

type builtCommand struct {
	spec      commandSpec
	argv      []string
	stdin     []byte
	value     []byte // direct agent answer for tools.version
	output    string
	overwrite bool
	authExport bool
	exportFormat string
	tempExport string
}

func buildCommand(request finiteRequest) (*builtCommand, error) {
	spec, ok := catalog[request.Command]
	if !ok && request.Command != "tools.capabilities" {
		return nil, fmt.Errorf("unsupported command %q", request.Command)
	}
	if !ok {
		spec = commandSpec{ID: "tools.capabilities", TimeoutMs: 5000, OutputKind: "json"}
	}
	args, err := parseArgs(request.Args)
	if err != nil {
		return nil, err
	}
	built := &builtCommand{spec: spec}
	if request.Command == "tools.version" || request.Command == "tools.capabilities" {
		if err := rejectUnknown(args); err != nil {
			return nil, err
		}
		if request.Command == "tools.version" {
			payload, _ := json.Marshal(map[string]any{
				"agent": agentVersion, "upstream": upstreamVersion(), "protocol": protocolVersion,
				"catalog": len(catalogIDs("")),
			})
			built.value = payload
		} else {
			ids := catalogIDs("")
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			payload, _ := json.Marshal(map[string]any{
				"catalogVersion": "1", "agentVersion": agentVersion, "upstreamVersion": upstreamVersion(),
				"protocol": protocolVersion, "commands": ids,
				"limits": map[string]any{"frameBytes": 4194304, "maxFrameBytes": 16777216, "minFrameBytes": 65536, "stdoutBytes": 16777216, "stderrBytes": 1048576, "maxSubscriptions": 64, "queueEvents": 256},
			})
			built.value = payload
		}
		return built, nil
	}
	if request.Command == "tools.verify" {
		if err := rejectUnknown(args); err != nil {
			return nil, err
		}
		built.argv = []string{"--version"}
		return built, nil
	}
	argv := append([]string{}, spec.Upstream...)
	projectScoped := spec.ProjectScoped
	_ = projectScoped
	switch request.Command {
	case "projects.list":
		if err := rejectUnknown(args); err != nil { return nil, err }
	case "apps.list":
		if err := rejectUnknown(args, "platform"); err != nil { return nil, err }
		platform, _, err := argString(args, "platform", false)
		if err != nil { return nil, err }
		if err := validatePlatform(platform, true); err != nil { return nil, err }
		if platform != "" { argv = append(argv, platform) }
	case "apps.sdkconfig":
		if err := rejectUnknown(args, "platform", "appId", "outputFile", "overwrite"); err != nil { return nil, err }
		platform, _, err := argString(args, "platform", true)
		if err != nil { return nil, err }
		appID, _, err := argString(args, "appId", true)
		if err != nil { return nil, err }
		if err := validatePlatform(platform, false); err != nil { return nil, err }
		if err := validateAppID(appID, platform); err != nil { return nil, err }
		argv = append(argv, platform, appID)
		if err := parseOutput(args, built); err != nil { return nil, err }
	case "database.get":
		if err := rejectUnknown(args, "path", "instance", "shallow", "orderBy", "orderByKey", "orderByValue", "limitToFirst", "limitToLast", "startAt", "endAt", "equalTo", "outputFile", "overwrite"); err != nil { return nil, err }
		path, _, err := argString(args, "path", true)
		if err != nil { return nil, err }
		if err := validatePath(path, false); err != nil { return nil, err }
		if err := appendInstance(args, &argv); err != nil { return nil, err }
		if err := buildQueryArgs(args, &argv); err != nil { return nil, err }
		if err := parseOutput(args, built); err != nil { return nil, err }
	case "database.set", "database.push", "database.update", "database.remove":
		if err := buildDatabaseWrite(request.Command, args, built, request.Options.Project); err != nil { return nil, err }
		argv = built.argv
	case "database.instances.list":
		if err := rejectUnknown(args); err != nil { return nil, err }
	case "database.settings.get":
		if err := rejectUnknown(args, "path", "instance"); err != nil { return nil, err }
		path, _, err := argString(args, "path", true)
		if err != nil { return nil, err }
		if err := validatePath(path, true); err != nil { return nil, err }
		if err := appendInstance(args, &argv); err != nil { return nil, err }
		argv = append(argv, path)
	case "database.settings.set":
		if err := rejectUnknown(args, "path", "value", "instance", "force", "confirmProject"); err != nil { return nil, err }
		path, _, err := argString(args, "path", true)
		if err != nil { return nil, err }
		if err := validatePath(path, true); err != nil { return nil, err }
		value, present, err := argString(args, "value", true)
		if err != nil || !present { return nil, err }
		if len([]byte(value)) > 256 || !settingsValue.MatchString(value) {
			return nil, errors.New("settings value must be at most 256 characters matching ^[A-Za-z0-9_ .!=<>|&()+-]+$")
		}
		if err := requireConfirmation(args, request.Options.Project, false); err != nil { return nil, err }
		if err := appendInstance(args, &argv); err != nil { return nil, err }
		argv = append(argv, path, value)
	case "firestore.indexes":
		if err := rejectUnknown(args); err != nil { return nil, err }
	case "functions.list":
		if err := rejectUnknown(args); err != nil { return nil, err }
	case "functions.log":
		if err := rejectUnknown(args, "only", "lines"); err != nil { return nil, err }
		if raw, ok := args["only"]; ok {
			var names []string
			if err := json.Unmarshal(raw, &names); err != nil || len(names) == 0 {
				return nil, errors.New("only must be a nonempty collection of function names")
			}
			for _, name := range names {
				if !functionRe.MatchString(name) { return nil, fmt.Errorf("invalid function name %q", name) }
			}
			argv = append(argv, "--only", strings.Join(names, ","))
		}
		lines := int64(50)
		if value, present, err := argInt(args, "lines"); err != nil {
			return nil, err
		} else if present {
			lines = value
		}
		if lines < 1 || lines > 1000 { return nil, errors.New("lines must be bounded 1 to 1000") }
		argv = append(argv, "--lines", strconv.FormatInt(lines, 10))
	case "remoteconfig.get":
		if err := rejectUnknown(args, "version", "outputFile", "overwrite"); err != nil { return nil, err }
		if raw, ok := args["version"]; ok {
			version, err := validatePositiveInt(raw, "version")
			if err != nil { return nil, err }
			argv = append(argv, "--version", strconv.FormatInt(version, 10))
		}
		if err := parseOutput(args, built); err != nil { return nil, err }
	case "remoteconfig.versions.list":
		if err := rejectUnknown(args); err != nil { return nil, err }
	case "remoteconfig.rollback":
		if err := rejectUnknown(args, "version", "force", "confirmProject"); err != nil { return nil, err }
		raw, ok := args["version"]
		if !ok { return nil, errors.New("missing argument \"version\"") }
		version, err := validatePositiveInt(raw, "version")
		if err != nil { return nil, err }
		if err := requireConfirmation(args, request.Options.Project, false); err != nil { return nil, err }
		argv = append(argv, "--version-number", strconv.FormatInt(version, 10))
	case "extensions.list":
		if err := rejectUnknown(args); err != nil { return nil, err }
	case "extensions.info":
		if err := rejectUnknown(args, "name"); err != nil { return nil, err }
		name, _, err := argString(args, "name", true)
		if err != nil { return nil, err }
		if !extensionRe.MatchString(name) { return nil, fmt.Errorf("invalid extension name %q", name) }
		argv = append(argv, name)
	case "auth.export":
		if err := rejectUnknown(args, "outputFile", "format", "overwrite", "force", "confirmProject"); err != nil { return nil, err }
		format, _, err := argString(args, "format", false)
		if err != nil { return nil, err }
		if format == "" { format = "json" }
		if format != "json" && format != "csv" { return nil, errors.New("format must be json or csv") }
		if err := requireConfirmation(args, request.Options.Project, false); err != nil { return nil, err }
		output, _, err := argString(args, "outputFile", true)
		if err != nil { return nil, err }
		if output == "" { return nil, errors.New("outputFile is required") }
		built.output = output
		built.overwrite, _, _ = argBool(args, "overwrite")
		built.authExport = true
		built.exportFormat = format
	default:
		return nil, fmt.Errorf("unsupported command %q", request.Command)
	}
	if request.Command != "database.set" && request.Command != "database.push" && request.Command != "database.update" && request.Command != "database.remove" {
		built.argv = argv
	}
	if spec.ProjectScoped {
		if strings.TrimSpace(request.Options.Project) == "" {
			return nil, errors.New("project is required for this command")
		}
		if err := validateProjectID(request.Options.Project); err != nil { return nil, err }
		built.argv = append(built.argv, "--project", request.Options.Project)
	}
	if request.Options.Account != "" {
		if err := validateAccount(request.Options.Account); err != nil { return nil, err }
		built.argv = append(built.argv, "--account", request.Options.Account)
	}
	if built.authExport {
		// auth:export FILE --format json; the agent supplies a temporary profile path
		// at execution time, so insert a placeholder handled by exec.
		built.argv = append(built.argv, "--format", built.exportFormat)
	} else if spec.OutputKind != "text" && request.Command != "tools.verify" {
		built.argv = append(built.argv, "--json", "--non-interactive")
	}
	if request.Command == "tools.verify" {
		// --version takes no other flags
	}
	built.timeout()
	return built, nil
}

func (b *builtCommand) timeout() {}

func appendInstance(args map[string]json.RawMessage, argv *[]string) error {
	instance, present, err := argString(args, "instance", false)
	if err != nil { return err }
	if present {
		if err := validateInstance(instance); err != nil { return err }
		*argv = append(*argv, "--instance", instance)
	}
	return nil
}

func buildQueryArgs(args map[string]json.RawMessage, argv *[]string) error {
	_, shallowPresent, err := argBool(args, "shallow")
	if err != nil { return err }
	orderBy, orderByPresent, err := argString(args, "orderBy", false)
	if err != nil { return err }
	_, keyPresent, err := argBool(args, "orderByKey")
	if err != nil { return err }
	_, valuePresent, err := argBool(args, "orderByValue")
	if err != nil { return err }
	ordering := 0
	if orderByPresent { ordering++; if orderBy == "" { return errors.New("orderBy must not be empty") } }
	if keyPresent { ordering++ }
	if valuePresent { ordering++ }
	if ordering > 1 { return errors.New("at most one of orderBy, orderByKey, orderByValue is allowed") }
	filterUsed := false
	for _, name := range []string{"limitToFirst", "limitToLast", "startAt", "endAt", "equalTo"} {
		if _, ok := args[name]; ok { filterUsed = true }
	}
	if filterUsed && ordering == 0 { return errors.New("ordering is required for limit/range options") }
	if shallowPresent && (ordering > 0 || filterUsed) { return errors.New("shallow cannot be combined with ordering or filtering") }
	if shallowPresent { *argv = append(*argv, "--shallow") }
	if orderByPresent { *argv = append(*argv, "--order-by", orderBy) }
	if keyPresent { *argv = append(*argv, "--order-by-key") }
	if valuePresent { *argv = append(*argv, "--order-by-value") }
	for _, name := range []string{"limitToFirst", "limitToLast"} {
		if n, present, err := argInt(args, name); err != nil { return err } else if present {
			if n < 1 { return fmt.Errorf("%s must be positive", name) }
			flag := "--limit-to-first"
			if name == "limitToLast" { flag = "--limit-to-last" }
			*argv = append(*argv, flag, strconv.FormatInt(n, 10))
		}
	}
	for _, pair := range [][2]string{{"startAt", "--start-at"}, {"endAt", "--end-at"}, {"equalTo", "--equal-to"}} {
		if raw, ok := args[pair[0]]; ok {
			encoded, err := json.Marshal(json.RawMessage(raw))
			if err != nil { return err }
			// json.Marshal of RawMessage yields compact JSON; unquote the outer string.
			var compact string
			if err := json.Unmarshal(encoded, &compact); err != nil {
				compact = string(raw)
			}
			compact = trimmed(json.RawMessage(compact))
			if !json.Valid([]byte(compact)) {
				compact = trimmed(json.RawMessage(encoded))
			}
			*argv = append(*argv, pair[1], compact)
		}
	}
	return nil
}

func parseOutput(args map[string]json.RawMessage, built *builtCommand) error {
	output, present, err := argString(args, "outputFile", false)
	if err != nil { return err }
	if present {
		if output == "" { return errors.New("outputFile must not be empty") }
		if !filepath.IsAbs(output) { return errors.New("outputFile must be absolute") }
		overwrite, _, err := argBool(args, "overwrite")
		if err != nil { return err }
		if _, err := os.Stat(output); err == nil && !overwrite {
			return errors.New("outputFile exists and overwrite is not true")
		}
		built.output = output
		built.overwrite = overwrite
	}
	return nil
}

func requireConfirmation(args map[string]json.RawMessage, project string, rootToo bool) error {
	force, present, err := argBool(args, "force")
	if err != nil { return err }
	if !present || !force { return errors.New("force: true is required") }
	confirm, _, err := argString(args, "confirmProject", true)
	if err != nil { return err }
	if confirm != project { return errors.New("confirmProject must equal the context project") }
	if rootToo {
		root, _, err := argBool(args, "confirmRoot")
		if err != nil { return err }
		if !root { return errors.New("confirmRoot: true is required at root") }
	}
	return nil
}

func buildDatabaseWrite(command string, args map[string]json.RawMessage, built *builtCommand, project string) error {
	path, _, err := argString(args, "path", true)
	if err != nil { return err }
	if err := validatePath(path, false); err != nil { return err }
	isRoot := path == "/"
	destructive := command != "database.push"
	allowed := []string{"path", "instance", "disableTriggers", "force", "confirmProject", "confirmRoot"}
	if command != "database.remove" { allowed = append(allowed, "value", "inputFile") }
	if err := rejectUnknown(args, allowed...); err != nil { return err }
	if destructive {
		force, present, err := argBool(args, "force")
		if err != nil { return err }
		if !present || !force { return errors.New("force: true is required") }
		confirm, present, err := argString(args, "confirmProject", true)
		if err != nil || !present { return err }
		if confirm != project { return errors.New("confirmProject must equal the context project") }
		if isRoot {
			root, present, err := argBool(args, "confirmRoot")
			if err != nil { return err }
			if !present || !root { return errors.New("confirmRoot: true is required at root") }
		}
	}
	argv := []string{}
	token := map[string]string{
		"database.set": "database:set", "database.push": "database:push",
		"database.update": "database:update", "database.remove": "database:remove",
	}[command]
	argv = append(argv, token, path)
	if err := appendInstance(args, &argv); err != nil { return err }
	if disable, present, err := argBool(args, "disableTriggers"); err != nil {
		return err
	} else if present && disable {
		argv = append(argv, "--disable-triggers")
	}
	if destructive { argv = append(argv, "--force") }
	if command != "database.remove" {
		valueRaw, hasValue := args["value"]
		inputFile, hasFile, err := argString(args, "inputFile", false)
		if err != nil { return err }
		if hasValue == hasFile { return errors.New("exactly one of value and inputFile must be supplied") }
		var payload []byte
		if hasFile {
			if inputFile == "" || !filepath.IsAbs(inputFile) { return errors.New("inputFile must be an absolute path") }
			payload, err = os.ReadFile(inputFile)
			if err != nil { return fmt.Errorf("inputFile could not be read") }
		} else {
			payload = []byte(trimmed(valueRaw))
			if !json.Valid(payload) { return errors.New("value must be valid JSON") }
		}
		if err := validateJSONKeys(payload, 0); err != nil { return err }
		if command == "database.update" {
			trimmedPayload := bytes.TrimSpace(payload)
			if len(trimmedPayload) == 0 || trimmedPayload[0] != '{' { return errors.New("database.update value must be a JSON object") }
			var object map[string]json.RawMessage
			if err := json.Unmarshal(trimmedPayload, &object); err != nil { return errors.New("database.update value must be a JSON object") }
			for key := range object {
				if strings.Contains(key, "/") { return errors.New("multi-path update keys containing / are not supported") }
			}
		}
		built.stdin = append(payload, '\n')
	}
	built.argv = argv
	return nil
}

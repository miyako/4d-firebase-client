//%attributes = {"invisible":true}
var $ignored : Integer
var $parameter; $name; $target : Text
var $request; $result; $report; $process; $spawn; $other; $caseValue; $limits : Object
var $commands : Collection
var $i : Integer
var $arguments : Collection
var $tool : cs.FirebaseTools.Tools
var $requestFile; $statusFile : 4D.File
var $renamedExecutable : 4D.File
var $invalid : Variant
var HOST_StatusFile : 4D.File
var HOST_Phase : Text
var HOST_PreviousHandler : Text
$ignored:=Get database parameter(User param value; $parameter)
If (Is Windows)
	$requestFile:=File($parameter; fk platform path)
Else
	$requestFile:=File($parameter; fk posix path)
End if
$request:=JSON Parse($requestFile.getText())
If (Is Windows)
	$statusFile:=File($request.status; fk platform path)
Else
	$statusFile:=File($request.status; fk posix path)
End if
$statusFile.setText("{\"success\":false,\"phase\":\"starting\"}")
HOST_StatusFile:=$statusFile
HOST_Phase:="constructor"
HOST_PreviousHandler:=Method called on error(ek local)
ON ERR CALL("Host_error"; ek local)
$target:="macOS-universal"
If (Is Windows)
	$target:="Windows-x64"
End if
$tool:=cs.FirebaseTools.Tools.new($target; New object("cwd"; $requestFile.parent.platformPath; "profile"; $requestFile.parent.platformPath))
$report:=New object("success"; True; "finished"; False; "cases"; New collection)
$report.compiled:=$tool.context.cli.compiled
HOST_Phase:="renamed executable"
If (Is Windows)
	$renamedExecutable:=File($request.executable; fk platform path)
Else
	$renamedExecutable:=File($request.executable; fk posix path)
End if
$process:=cs.FirebaseTools._Process.new()
$report.renamedExecutable:=$process.execute($renamedExecutable; New collection("--version"))
If (Not($report.renamedExecutable.ok))
	$report.success:=False
End if
HOST_Phase:="feature cases"
If ($request.expectCompiled#$report.compiled)
	$report.success:=False
End if
$result:=$tool.capabilities()
$commands:=New collection
For ($i; 1; $result.value.commands.length)
	$commands.push(Null)
End for
$limits:=New object("maxSubscriptions"; $result.value.limits.maxSubscriptions)
$caseValue:=New object("protocol"; $result.value.protocol; "commands"; $commands; "limits"; $limits)
$report.cases.push(New object("ok"; $result.ok; "stdout"; JSON Stringify($caseValue); "stderr"; $result.stderr; "exitCode"; 0; "value"; $caseValue))
If (Not($result.ok))
	$report.success:=False
End if
$other:=$tool.database
$result:=$other.get("")
$report.invalid:=$result
If ($result.ok | ($result.error.code#"invalid_arguments"))
	$report.success:=False
End if
$result:=$tool.version()
$result.value.version:=$result.value.agent
$report.version:=$result
If (Not($result.ok))
	$report.success:=False
End if
If ($result.value.version # "21.0.0")
	$report.success:=False
End if
HOST_Phase:="missing executable"
$process:=cs.FirebaseTools._CLI.new("missing-cli"; $target)
$result:=$process.execute(New collection("--version"))
$report.missing:=$result
If ($result.error.code#"missing_executable")
	$report.success:=False
End if
$report.unsupported:=$result
HOST_Phase:="unsupported target"
$other:=cs.FirebaseTools.Tools.new("unsupported-target")
$result:=$other.capabilities()
$report.unsupported:=$result
If ($result.error.code#"unsupported_target")
	$report.success:=False
End if
HOST_Phase:="launch failure"
$process:=cs.FirebaseTools._Process.new()
$result:=$process.execute($requestFile; New collection)
$report.launch:=$result
If ($result.error.code#"launch_failed")
	$report.success:=False
End if
HOST_Phase:="File argument"
$result:=RunFileArg($renamedExecutable; $requestFile)
$report.fileArgument:=$result
If (Not($result.ok))
	$report.success:=False
End if
$report.rejectedArguments:=New collection
HOST_Phase:="scalar arguments"
For each ($invalid; New collection(123; 1.25; True; False; Null; Current date; Current time; New collection; New object))
	$process:=cs.FirebaseTools._Process.new()
$result:=$process.execute($requestFile; New collection($invalid))
	$report.rejectedArguments.push(New object("type"; Value type($invalid); "result"; $result))
	If ($result.ok | ($result.error.code#"invalid_argument"))
		$report.success:=False
	End if
End for each
$report.rejectedNul:=New collection
HOST_Phase:="NUL arguments"
For each ($name; New collection(Char(0)+"prefix"; "middle"+Char(0)+"suffix"; "trailing"+Char(0)))
	$process:=cs.FirebaseTools._Process.new()
$result:=$process.execute($requestFile; New collection($name))
	$report.rejectedNul.push($result)
	If ($result.ok | ($result.error.code#"invalid_argument"))
		$report.success:=False
	End if
End for each
$process:=cs.FirebaseTools._Process.new()
$report.missingFile:=$process.execute(Null; New collection)
$process:=cs.FirebaseTools._Process.new()
$report.missingArguments:=$process.execute($requestFile; Null)
If ($report.missingFile.ok | ($report.missingFile.error.code#"invalid_argument"))
	$report.success:=False
End if
If ($report.missingArguments.ok | ($report.missingArguments.error.code#"invalid_argument"))
	$report.success:=False
End if
HOST_Phase:="Folder argument"
$result:=RunFileArg($renamedExecutable; $requestFile.parent)
$report.folderArgument:=$result
If (Not($result.ok))
	$report.success:=False
End if
$report.finished:=True
ON ERR CALL(HOST_PreviousHandler; ek local)
$statusFile.setText(JSON Stringify($report))
HOST_StatusFile:=Null
HOST_Phase:=""
HOST_PreviousHandler:=""
QUIT 4D

property executableName : Text
property target : Text
property _verified : Boolean
property _verification : Object

Class constructor($executableName : Text; $target : Text)
	This.executableName:=$executableName
	This.target:=$target
	This._verified:=False
	This._verification:=Null

Function get compiled()->$compiled : Boolean
	$compiled:=Is compiled mode

Function file()->$file : 4D.File
	var $platform; $name : Text
	If (Not(Match regex("^[a-z][a-z0-9-]{0,62}$"; This.executableName)))
		return Null
	End if
	$name:=This.executableName
	Case of
		: (Is macOS)
			If (This.target#"macOS-universal")
				return Null
			End if
			$platform:="macOS"
		: (Is Windows)
			If (This.target#"Windows-x64")
				return Null
			End if
			$platform:="Windows"
			$name+=".exe"
		Else
			return Null
	End case
	$file:=Folder("/RESOURCES").folder("bin").folder($platform).file($name)
	If (Not($file.exists))
		return Null
	End if
	return File($file.platformPath; fk platform path)

Function targetError()->$error : Object
	Case of
		: (Is macOS)
			If (This.target#"macOS-universal")
				return New object("code"; "unsupported_target"; "message"; "macOS requires the explicit macOS-universal target")
			End if
		: (Is Windows)
			If (This.target#"Windows-x64")
				return New object("code"; "unsupported_target"; "message"; "Windows requires the explicit Windows-x64 target; ARM64 is unsupported")
			End if
		Else
			return New object("code"; "unsupported_target"; "message"; "Only macOS and Windows hosts are supported")
	End case
	return Null

Function execute($arguments : Collection; $stdin : Variant; $timeoutSeconds : Variant)->$result : Object
	var $file : 4D.File
	var $error : Object
	$error:=This.targetError()
	If ($error#Null)
		return New object("ok"; False; "error"; $error)
	End if
	If (Not(Match regex("^[a-z][a-z0-9-]{0,62}$"; This.executableName)))
		return New object("ok"; False; "error"; New object("code"; "invalid_arguments"; "message"; "Executable name must be a CLI basename, not a path"))
	End if
	If ($arguments=Null)
		return New object("ok"; False; "error"; New object("code"; "invalid_arguments"; "message"; "Arguments collection is required"))
	End if
	$file:=This.file()
	If ($file=Null)
		return New object("ok"; False; "error"; New object("code"; "missing_executable"; "message"; "Agent executable is missing from component Resources/bin for the selected target"))
	End if
	$result:=cs._Process.new().execute($file; $arguments; $stdin; $timeoutSeconds)
	return $result

Function request($request : Object; $stdin : Variant; $timeoutSeconds : Variant)->$result : Object
	var $process : Object
	var $previous : Text
	var $parseErrors : Collection
	var CLI_LastErrors : Collection
	var $payload : Variant
	$process:=This.execute(New collection("exec"); JSON Stringify($request); $timeoutSeconds)
	If ($process.ok)
		$previous:=Method called on error(ek local)
		CLI_LastErrors:=Null
		ON ERR CALL("_CaptureError"; ek local)
		$payload:=JSON Parse($process.stdout)
		ON ERR CALL($previous; ek local)
		$parseErrors:=CLI_LastErrors
		CLI_LastErrors:=Null
		If (($parseErrors#Null) | (Value type($payload)#Is object))
			return New object("ok"; False; "command"; ""; "error"; New object("code"; "malformed_protocol"; "message"; "Agent result must be a JSON object"); "exitCode"; $process.exitCode; "stdout"; ""; "stderr"; $process.stderr)
		End if
		return $payload
	Else
		If (($process.exitCode=2) | ($process.exitCode=3))
			$previous:=Method called on error(ek local)
			CLI_LastErrors:=Null
			ON ERR CALL("_CaptureError"; ek local)
			$payload:=JSON Parse($process.stderr)
			ON ERR CALL($previous; ek local)
			$parseErrors:=CLI_LastErrors
			CLI_LastErrors:=Null
			If (($parseErrors=Null) & (Value type($payload)=Is object) & (Value type($payload.error)=Is object))
				return New object("ok"; False; "command"; ""; "error"; $payload.error; "exitCode"; $process.exitCode; "stdout"; ""; "stderr"; $process.stderr)
			End if
			If ($process.exitCode=2)
				return New object("ok"; False; "command"; ""; "error"; New object("code"; "invalid_arguments"; "message"; $process.stderr); "exitCode"; $process.exitCode; "stdout"; ""; "stderr"; $process.stderr)
			End if
			return New object("ok"; False; "command"; ""; "error"; New object("code"; "agent_failed"; "message"; $process.stderr); "exitCode"; $process.exitCode; "stdout"; ""; "stderr"; $process.stderr)
		End if
		return New object("ok"; False; "command"; ""; "error"; $process.error; "exitCode"; $process.exitCode; "stdout"; ""; "stderr"; $process.stderr)
	End if

Function verify()->$result : Object
	If (This._verified)
		return This._verification
	End if
	var $process : Object
	var $payload : Variant
	var $previous : Text
	var $parseErrors : Collection
	var CLI_LastErrors : Collection
	$process:=This.execute(New collection("--version"); ""; 10)
	If (Not($process.ok))
		This._verified:=True
		This._verification:=New object("ok"; False; "error"; New object("code"; "agent_failed"; "message"; "Agent probe failed"))
		return This._verification
	End if
	$previous:=Method called on error(ek local)
	CLI_LastErrors:=Null
	ON ERR CALL("_CaptureError"; ek local)
	$payload:=JSON Parse($process.stdout)
	ON ERR CALL($previous; ek local)
	$parseErrors:=CLI_LastErrors
	CLI_LastErrors:=Null
	If (($parseErrors#Null) | (Value type($payload)#Is object) | (Value type($payload.protocol)#Is real) & (Value type($payload.protocol)#Is longint))
		This._verified:=True
		This._verification:=New object("ok"; False; "error"; New object("code"; "malformed_protocol"; "message"; "Agent --version response is malformed"))
		return This._verification
	End if
	If (($payload.protocol#1) | (Value type($payload.version)#Is text))
		This._verified:=True
		This._verification:=New object("ok"; False; "error"; New object("code"; "malformed_protocol"; "message"; "Agent --version protocol or version is invalid"))
		return This._verification
	End if
	This._verified:=True
	This._verification:=New object("ok"; True; "value"; $payload)
	return This._verification

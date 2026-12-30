property target : Text
property options : Object
property project : Text
property cwd : 4D.Folder
property profile : 4D.Folder
property credentials : 4D.File
property hasCwd : Boolean
property hasProfile : Boolean
property hasCredentials : Boolean
property account : Text
property timeoutMs : Integer
property proxy : Object
property debug : Boolean
property cli : cs._CLI

Class constructor($target : Text; $options : Object)
	This.target:=$target
	This.options:=$options
	This.project:=""
	This.hasCwd:=False
	This.hasProfile:=False
	This.hasCredentials:=False
	This.account:=""
	This.timeoutMs:=30000
	This.proxy:=Null
	This.debug:=False
	If ($options#Null)
		If (Value type($options.project)=Is text)
			This.project:=$options.project
		End if
		If (Value type($options.cwd)=Is object)
			If (OB Instance of($options.cwd; 4D.Folder))
				This.cwd:=$options.cwd
				This.hasCwd:=True
			End if
		Else
			If (Value type($options.cwd)=Is text)
				This.cwd:=Folder($options.cwd; fk platform path)
				This.hasCwd:=True
			End if
		End if
		If (Value type($options.profile)=Is object)
			If (OB Instance of($options.profile; 4D.Folder))
				This.profile:=$options.profile
				This.hasProfile:=True
			End if
		Else
			If (Value type($options.profile)=Is text)
				This.profile:=Folder($options.profile; fk platform path)
				This.hasProfile:=True
			End if
		End if
		If (Value type($options.credentials)=Is object)
			If (OB Instance of($options.credentials; 4D.File))
				This.credentials:=$options.credentials
				This.hasCredentials:=True
			End if
		Else
			If (Value type($options.credentials)=Is text)
				This.credentials:=File($options.credentials; fk platform path)
				This.hasCredentials:=True
			End if
		End if
		If ((Not(This.hasCredentials)) & (Value type($options.credentialsFile)=Is text))
			This.credentials:=File($options.credentialsFile; fk platform path)
			This.hasCredentials:=True
		End if
		If (Value type($options.account)=Is text)
			This.account:=$options.account
		End if
		If ((Value type($options.timeoutMs)=Is real) | (Value type($options.timeoutMs)=Is longint))
			This.timeoutMs:=$options.timeoutMs
		End if
		If (Value type($options.proxy)=Is object)
			This.proxy:=$options.proxy
		End if
		If (Value type($options.debug)=Is boolean)
			This.debug:=$options.debug
		End if
	End if
	This.cli:=cs._CLI.new("firebase-agent"; $target)

Function validationError()->$error : Object
	$error:=This.cli.targetError()
	If ($error#Null)
		return $error
	End if
	If (Not(This.hasCwd))
		return New object("code"; "invalid_arguments"; "message"; "cwd Folder is required")
	End if
	If (Not(This.cwd.exists))
		return New object("code"; "invalid_arguments"; "message"; "cwd Folder must exist")
	End if
	If (Not(This.hasProfile))
		return New object("code"; "invalid_arguments"; "message"; "profile Folder is required")
	End if
	If (This.hasCredentials)
		If (Not(This.credentials.exists))
			return New object("code"; "invalid_arguments"; "message"; "credentials File must exist")
		End if
	End if
	If ((This.timeoutMs<1000) | (This.timeoutMs>600000))
		return New object("code"; "invalid_arguments"; "message"; "timeoutMs must be bounded 1000 to 600000")
	End if
	If (This.account#"")
		$error:=cs._Validate.new().account(This.account)
		If ($error#Null)
			return $error
		End if
	End if
	If (This.project#"")
		If (Value type(This.project)#Is text)
			return New object("code"; "invalid_arguments"; "message"; "project must be Text")
		End if
	End if
	return Null

Function protocolOptions()->$options : Object
	$options:=New object("target"; This.target; "project"; This.project; "account"; This.account; "timeoutMs"; This.timeoutMs; "debug"; This.debug)
	If (This.hasCwd)
		$options.cwd:=This.cwd.platformPath
	End if
	If (This.hasProfile)
		$options.profile:=This.profile.platformPath
	End if
	If (This.hasCredentials)
		$options.credentialsFile:=This.credentials.platformPath
	End if
	If (This.proxy#Null)
		$options.proxy:=This.proxy
	End if
	return $options

Function invoke($command : Text; $args : Object; $timeoutOverride : Integer)->$result : Object
	var $error : Object
	var $stdin : Text
	var $request : Object
	var $timeout : Integer
	var $backstop : Integer
	var $padding : Text
	var $i : Integer
	$error:=This.validationError()
	If ($error#Null)
		return New object("ok"; False; "command"; $command; "error"; $error; "stdout"; ""; "stderr"; "")
	End if
	$stdin:=""
	If (Value type($args)=Is object)
		If (Value type($args.value)=Is text)
			$stdin:=$args.value
		End if
	End if
	$timeout:=This.timeoutMs
	If (Num($timeoutOverride)>0)
		$timeout:=$timeoutOverride
	End if
	$backstop:=Int(($timeout+999)/1000)+10
	$padding:=""
	For ($i; 1; 512)
		$padding:=$padding+" "
	End for
	// Request frames place padding first so the payload sits beyond the 4D debug
	// log argument prefix. value/object fields are constructed last.
	$request:=New object("padding"; $padding; "protocol"; 1; "id"; Generate UUID; "command"; $command; "args"; $args; "options"; This.protocolOptions())
	$result:=This.cli.request($request; $stdin; $backstop)
	If (Value type($result)#Is object)
		If (Not(Value type($result.ok)=Is boolean))
			return New object("ok"; False; "command"; $command; "error"; New object("code"; "malformed_protocol"; "message"; "Agent result is missing the ok flag"); "stdout"; ""; "stderr"; "")
		End if
	End if
	return $result

Function readInputFile($file : 4D.File)->$value : Variant
	If ($file=Null)
		return Null
	End if
	return $file.getText("utf-8")

Function fileOption($args : Object; $name : Text; $file : Variant; $overwrite : Variant)->$error : Object
	If ($file=Null)
		return Null
	End if
	If (Not(OB Instance of($file; 4D.File)))
		return New object("code"; "invalid_arguments"; "message"; $name+" must be a 4D.File")
	End if
	$args[$name]:=$file.platformPath
	If (Value type($overwrite)=Is boolean)
		$args.overwrite:=$overwrite
	End if
	return Null

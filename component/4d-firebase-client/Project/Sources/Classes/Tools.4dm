property context : cs._Context
property target : Text
property options : Object

Class constructor($target : Text; $options : Object)
	This.target:=$target
	This.options:=$options
	This.context:=cs._Context.new($target; $options)

Function get projects()->$value : Object
	$value:=cs.Projects.new(This.target; This.options)

Function get apps()->$value : Object
	$value:=cs.Apps.new(This.target; This.options)

Function get database()->$value : Object
	$value:=cs.Database.new(This.target; This.options)

Function get firestore()->$value : Object
	$value:=cs.Firestore.new(This.target; This.options)

Function get functions()->$value : Object
	$value:=cs.Functions.new(This.target; This.options)

Function get auth()->$value : Object
	$value:=cs.Auth.new(This.target; This.options)

Function get remoteConfig()->$value : Object
	$value:=cs.RemoteConfig.new(This.target; This.options)

Function get extensions()->$value : Object
	$value:=cs.Extensions.new(This.target; This.options)

Function version()->$result : Object
	$result:=This.context.invoke("tools.version"; New object; 5000)
	If ($result.ok)
		var $error : Object
		$error:=This.context.cli.verify()
		If (Not($error.ok))
			return New object("ok"; False; "command"; "tools.version"; "error"; $error.error; "stdout"; ""; "stderr"; "")
		End if
	End if
	return $result

Function verify()->$result : Object
	$result:=This.context.invoke("tools.verify"; New object; 15000)
	return $result

Function capabilities()->$result : Object
	$result:=This.context.invoke("tools.capabilities"; New object; 5000)
	return $result

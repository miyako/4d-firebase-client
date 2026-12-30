property context : cs._Context

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)

Function list($platform : Text; $options : Object)->$result : Object
	var $error : Object
	If (($platform#"") & (cs._Validate.new().platform($platform)#Null))
		return New object("ok"; False; "command"; "apps.list"; "error"; cs._Validate.new().platform($platform); "stdout"; ""; "stderr"; "")
	End if
	$result:=This.context.invoke("apps.list"; New object("platform"; $platform); 30000)
	return $result

Function sdkConfig($platform : Text; $appId : Text; $options : Object)->$result : Object
	var $error : Object
	var $args : Object
	$error:=cs._Validate.new().platform($platform)
	If ($error#Null)
		return New object("ok"; False; "command"; "apps.sdkconfig"; "error"; $error; "stdout"; ""; "stderr"; "")
	End if
	$error:=cs._Validate.new().appId($appId; $platform)
	If ($error#Null)
		return New object("ok"; False; "command"; "apps.sdkconfig"; "error"; $error; "stdout"; ""; "stderr"; "")
	End if
	$args:=New object("platform"; $platform; "appId"; $appId)
	If ($options#Null)
		$error:=This.context.fileOption($args; "outputFile"; $options.outputFile; $options.overwrite)
		If ($error#Null)
			return New object("ok"; False; "command"; "apps.sdkconfig"; "error"; $error; "stdout"; ""; "stderr"; "")
		End if
	End if
	$result:=This.context.invoke("apps.sdkconfig"; $args; 30000)
	return $result

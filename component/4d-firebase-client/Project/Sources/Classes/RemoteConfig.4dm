property context : cs._Context

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)

Function get($options : Object)->$result : Object
	var $error : Object
	var $args : Object
	$args:=New object
	If ($options#Null)
		If ($options.version#Null)
			$args.version:=$options.version
		End if
		$error:=This.context.fileOption($args; "outputFile"; $options.outputFile; $options.overwrite)
		If ($error#Null)
			return New object("ok"; False; "command"; "remoteconfig.get"; "error"; $error; "stdout"; ""; "stderr"; "")
		End if
	End if
	$result:=This.context.invoke("remoteconfig.get"; $args; 30000)
	return $result

Function versionsList($options : Object)->$result : Object
	$result:=This.context.invoke("remoteconfig.versions.list"; New object; 30000)
	return $result

Function rollback($version : Integer; $options : Object)->$result : Object
	var $args : Object
	$args:=New object("version"; $version)
	If ($options#Null)
		If ($options.force#Null)
			$args.force:=$options.force
		End if
		If ($options.confirmProject#Null)
			$args.confirmProject:=$options.confirmProject
		End if
	End if
	$result:=This.context.invoke("remoteconfig.rollback"; $args; 60000)
	return $result

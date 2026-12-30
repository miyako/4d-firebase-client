property context : cs._Context

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)

Function get($path : Text; $options : Object)->$result : Object
	var $error : Object
	var $args : Object
	var $timeout : Integer
	var $names : Collection
	$error:=cs._Validate.new().path($path; False)
	If ($error#Null)
		return New object("ok"; False; "command"; "database.get"; "error"; $error; "stdout"; ""; "stderr"; "")
	End if
	$args:=New object("path"; $path)
	If ($options#Null)
		$names:=New collection("instance"; "shallow"; "orderBy"; "orderByKey"; "orderByValue"; "limitToFirst"; "limitToLast"; "startAt"; "endAt"; "equalTo"; "timeoutMs")
		For each ($name; $names)
			If ($options[$name]#Null)
				$args[$name]:=$options[$name]
			End if
		End for each
		$error:=This.context.fileOption($args; "outputFile"; $options.outputFile; $options.overwrite)
		If ($error#Null)
			return New object("ok"; False; "command"; "database.get"; "error"; $error; "stdout"; ""; "stderr"; "")
		End if
		If ($options.timeoutMs#Null)
			$timeout:=$options.timeoutMs
		End if
	End if
	$result:=This.context.invoke("database.get"; $args; $timeout)
	return $result

Function set($path : Text; $value : Variant; $options : Object)->$result : Object
	$result:=This._write("database.set"; $path; $value; $options; True)
	return $result

Function push($path : Text; $value : Variant; $options : Object)->$result : Object
	$result:=This._write("database.push"; $path; $value; $options; False)
	return $result

Function update($path : Text; $value : Object; $options : Object)->$result : Object
	$result:=This._write("database.update"; $path; $value; $options; True)
	return $result

Function remove($path : Text; $options : Object)->$result : Object
	$result:=This._write("database.remove"; $path; Null; $options; True)
	return $result

Function instancesList($options : Object)->$result : Object
	$result:=This.context.invoke("database.instances.list"; New object; 30000)
	return $result

Function settingsGet($path : Text; $options : Object)->$result : Object
	var $error : Object
	var $args : Object
	$error:=cs._Validate.new().path($path; True)
	If ($error#Null)
		return New object("ok"; False; "command"; "database.settings.get"; "error"; $error; "stdout"; ""; "stderr"; "")
	End if
	$args:=New object("path"; $path)
	If ($options#Null)
		If ($options.instance#Null)
			$args.instance:=$options.instance
		End if
	End if
	$result:=This.context.invoke("database.settings.get"; $args; 30000)
	return $result

Function settingsSet($path : Text; $value : Variant; $options : Object)->$result : Object
	var $error : Object
	var $args : Object
	$error:=cs._Validate.new().path($path; True)
	If ($error#Null)
		return New object("ok"; False; "command"; "database.settings.set"; "error"; $error; "stdout"; ""; "stderr"; "")
	End if
	If (Value type($value)#Is text)
		return New object("ok"; False; "command"; "database.settings.set"; "error"; New object("code"; "invalid_arguments"; "message"; "settings value must be Text"); "stdout"; ""; "stderr"; "")
	End if
	$args:=New object("path"; $path; "value"; $value)
	If ($options#Null)
		If ($options.instance#Null)
			$args.instance:=$options.instance
		End if
		If ($options.force#Null)
			$args.force:=$options.force
		End if
		If ($options.confirmProject#Null)
			$args.confirmProject:=$options.confirmProject
		End if
	End if
	$result:=This.context.invoke("database.settings.set"; $args; 60000)
	return $result

Function _write($command : Text; $path : Text; $value : Variant; $options : Object; $destructive : Boolean)->$result : Object
	var $error : Object
	var $args : Object
	var $isRoot : Boolean
	$error:=cs._Validate.new().path($path; False)
	If ($error#Null)
		return New object("ok"; False; "command"; $command; "error"; $error; "stdout"; ""; "stderr"; "")
	End if
	$isRoot:=($path="/")
	$args:=New object("path"; $path)
	If (($command#"database.remove") & ($value#Null))
		$args.value:=$value
	End if
	If ($options#Null)
		If ($options.instance#Null)
			$args.instance:=$options.instance
		End if
		If ($options.disableTriggers#Null)
			$args.disableTriggers:=$options.disableTriggers
		End if
		If ($options.inputFile#Null)
			If (Not(OB Instance of($options.inputFile; 4D.File)))
				return New object("ok"; False; "command"; $command; "error"; New object("code"; "invalid_arguments"; "message"; "inputFile must be a 4D.File"); "stdout"; ""; "stderr"; "")
			End if
			$args.inputFile:=$options.inputFile.platformPath
			If ($args.value#Null)
				OB REMOVE($args; "value")
			End if
		End if
		If ($destructive)
			If ($options.force#Null)
				$args.force:=$options.force
			End if
			If ($options.confirmProject#Null)
				$args.confirmProject:=$options.confirmProject
			End if
			If ($isRoot & ($options.confirmRoot#Null))
				$args.confirmRoot:=$options.confirmRoot
			End if
		End if
	End if
	If ($command="database.remove")
		If ($args.value#Null)
			OB REMOVE($args; "value")
		End if
	End if
	$result:=This.context.invoke($command; $args; 60000)
	return $result

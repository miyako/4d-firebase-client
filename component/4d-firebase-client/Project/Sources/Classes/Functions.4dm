property context : cs._Context

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)

Function list($options : Object)->$result : Object
	$result:=This.context.invoke("functions.list"; New object; 60000)
	return $result

Function log($options : Object)->$result : Object
	var $args : Object
	var $timeout : Integer
	$args:=New object
	$timeout:=60000
	If ($options#Null)
		If ($options.only#Null)
			$args.only:=$options.only
		End if
		If ($options.lines#Null)
			$args.lines:=$options.lines
		End if
		If ($options.timeoutMs#Null)
			$timeout:=$options.timeoutMs
		End if
	End if
	$result:=This.context.invoke("functions.log"; $args; $timeout)
	return $result

property context : cs._Context

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)

Function list($options : Object)->$result : Object
	$result:=This.context.invoke("extensions.list"; New object; 60000)
	return $result

Function info($name : Text; $options : Object)->$result : Object
	var $args : Object
	$args:=New object("name"; $name)
	$result:=This.context.invoke("extensions.info"; $args; 30000)
	return $result

property context : cs._Context

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)

Function list($options : Object)->$result : Object
	$result:=This.context.invoke("projects.list"; New object; 30000)
	return $result

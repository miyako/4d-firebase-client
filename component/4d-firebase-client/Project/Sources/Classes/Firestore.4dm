property context : cs._Context

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)

Function indexes()->$result : Object
	$result:=This.context.invoke("firestore.indexes"; New object; 60000)
	return $result

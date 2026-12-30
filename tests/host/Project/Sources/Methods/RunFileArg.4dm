//%attributes = {"invisible":true}
#DECLARE($executable : 4D.File; $argument : Variant)->$result : Object
var $process : cs.FirebaseTools._Process
var $arguments : Collection
$process:=cs.FirebaseTools._Process.new()
$arguments:=New collection
$arguments.push("--version")
$arguments.push($argument)
$result:=$process.execute($executable; $arguments)

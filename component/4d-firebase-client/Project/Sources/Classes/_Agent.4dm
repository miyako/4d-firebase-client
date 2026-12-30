property client : cs.RealtimeClient
property state : Text

Class constructor($client : cs.RealtimeClient)
	This.client:=$client
	This.state:="starting"

Function get processID()->$id : Integer
	$id:=This.client._processID

Function get ready()->$ready : Boolean
	$ready:=This.client.ready

Function get failed()->$failed : Boolean
	$failed:=This.client.failed

Function stop()
	This.state:="stopping"
	This.client.stop()
	This.state:="stopped"

Function terminate()
	This.client.terminate()
	This.state:="stopped"

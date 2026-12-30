property dataType : Text
property encoding : Text
property hideWindow : Boolean
property timeout : Integer
property client : Object
property buffer : Text

Class constructor($client : Object)
	This.dataType:="text"
	This.encoding:="UTF-8"
	This.hideWindow:=True
	This.timeout:=0
	This.client:=$client
	This.buffer:=""

Function onData($worker : Object; $info : Object)
	If (This.client#Null)
		This.client._receive($info.data)
	End if

Function onDataError($worker : Object; $info : Object)
	If (This.client#Null)
		This.client._stderr($info.data)
	End if

Function onError($worker : Object; $info : Object)
	If (This.client#Null)
		This.client._workerError($worker.errors)
	End if

Function onTerminate($worker : Object)
	If (This.client#Null)
		This.client._terminated($worker)
	End if

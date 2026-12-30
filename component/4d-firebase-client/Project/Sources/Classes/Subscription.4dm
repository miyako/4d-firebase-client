property client : cs.RealtimeClient
property _delegate : Object
property _status : Text
property _error : Object
property _options : Object

Class constructor($client : cs.RealtimeClient; $id : Text; $options : Object)
	This.client:=$client
	This._options:=$options
	This._status:="starting"
	This._error:=Null
	This._delegate:=Null
	If ($options#Null)
		If (Value type($options.delegate)=Is object)
			This._delegate:=$options.delegate
		End if
	End if

Function get id()->$result : Text
	$result:=This._options.id

Function get status()->$result : Text
	$result:=This._status

Function close()
	This.client.unsubscribe(This._options.id)
	This._status:="stopped"

Function _setStatus($state : Text; $error : Object)
	This._status:=$state
	This._error:=$error

Function _receiveStatus($frame : Object)
	This._status:=$frame.state
	If ($frame.error#Null)
		This._error:=$frame.error
	Else
		This._error:=Null
	End if
	This._notify("onStatus"; $frame)

Function _receiveEvent($frame : Object)
	This._notify("onEvent"; $frame)

Function _receiveError($error : Object)
	This._error:=$error
	This._notify("onError"; New object("error"; $error))

Function _notify($name : Text; $payload : Object)
	If (This._delegate#Null)
		If ($name="onStatus")
			This._delegate.onStatus($payload)
		End if
		If ($name="onEvent")
			This._delegate.onEvent($payload)
		End if
		If ($name="onError")
			This._delegate.onError($payload)
		End if
	End if

Function _makeAuthRefresh($request : Object)->$response : Object
	var $answer : Variant
	var $padding : Text
	var $i : Integer
	$padding:=""
	For ($i; 1; 512)
		$padding:=$padding+" "
	End for
	$response:=New object("padding"; $padding; "protocol"; 1; "seq"; This.client._seq+1; "kind"; "authRefreshResult"; "requestId"; $request.requestId)
	If (This._delegate#Null)
		$answer:=This._delegate.onAuthRefresh($request)
		If (Value type($answer)=Is object)
			If (Value type($answer.idToken)=Is text)
				$response.idToken:=$answer.idToken
			End if
			If (Value type($answer.expiresAt)=Is text)
				$response.expiresAt:=$answer.expiresAt
			End if
			If (Value type($answer.error)=Is text)
				$response.error:=$answer.error
			End if
			return $response
		End if
	End if
	$response.error:="host did not provide a refreshed token"
	return $response

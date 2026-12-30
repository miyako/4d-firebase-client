property context : cs._Context
property _worker : 4D.SystemWorker
property _host : cs._RealtimeHost
property _epoch : Text
property _seq : Integer
property _ready : Boolean
property _stopped : Boolean
property _failed : Boolean
property _subscriptions : Object
property _queue : Collection
property _buffer : Text
property _debug : Boolean
property _maxFrameBytes : Integer
property _proxy : Object
property _processID : Integer
property _delegate : Object

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)
	This._epoch:=""
	This._seq:=0
	This._ready:=False
	This._stopped:=False
	This._failed:=False
	This._subscriptions:=New object
	This._queue:=New collection
	This._buffer:=""
	This._debug:=False
	This._maxFrameBytes:=4194304
	This._proxy:=Null
	This._processID:=0
	This._delegate:=Null
	If ($options#Null)
		If (Value type($options.debug)=Is boolean)
			This._debug:=$options.debug
		End if
		If ($options.maxFrameBytes#Null)
			This._maxFrameBytes:=$options.maxFrameBytes
		End if
		If (Value type($options.proxy)=Is object)
			This._proxy:=$options.proxy
		End if
		If (Value type($options.delegate)=Is object)
			This._delegate:=$options.delegate
		End if
	End if
	This._start()

Function _start()->$error : Object
	var $padding : Text
	var $i : Integer
	$padding:=""
	For ($i; 1; 512)
		$padding:=$padding+" "
	End for
	var $file : 4D.File
	var $command : Text
	var $hello : Object
	$error:=This.context.validationError()
	If ($error#Null)
		This._failed:=True
		This._notifyError($error)
		return $error
	End if
	If ((This._maxFrameBytes<65536) | (This._maxFrameBytes>16777216))
		This._failed:=True
		$error:=New object("code"; "invalid_arguments"; "message"; "maxFrameBytes must be bounded 64 KiB to 16 MiB")
		This._notifyError($error)
		return $error
	End if
	$file:=This.context.cli.file()
	If ($file=Null)
		This._failed:=True
		$error:=New object("code"; "missing_executable"; "message"; "Agent executable is missing from component Resources/bin for the selected target")
		This._notifyError($error)
		return $error
	End if
	$command:=cs._Process.new().quote($file.path)+" serve"
	This._host:=cs._RealtimeHost.new(This)
	This._host.timeout:=0
	This._worker:=4D.SystemWorker.new($command; This._host)
	If (This._worker=Null)
		This._failed:=True
		$error:=New object("code"; "launch_failed"; "message"; "Agent serve process could not be started")
		This._notifyError($error)
		return $error
	End if
	This._processID:=This._worker.pid
	$hello:=New object("padding"; $padding; "protocol"; 1; "seq"; 1; "kind"; "hello"; "profile"; This.context.profile.platformPath; "maxFrameBytes"; This._maxFrameBytes; "debug"; This._debug)
	If (This._proxy#Null)
		$hello.proxy:=This._proxy
	End if
	This._seq:=1
	This._sendObject($hello)
	This._notifyStatus(New object("subscription"; ""; "state"; "connecting"))
	return Null

Function subscribe($options : Object)->$subscription : cs.Subscription
	var $id : Text
	var $created : cs.Subscription
	var $auth : Object
	If ($options=Null)
		$options:=New object
	End if
	$id:=$options.id
	If (($id=Null) | ($id=""))
		$id:=Generate UUID
	End if
	$created:=cs.Subscription.new(This; $id; $options)
	This._subscriptions[$id]:=$created
	If (This._failed)
		$created._setStatus("failed"; New object("code"; "agent_failed"; "message"; "Realtime client failed to start"))
		return $created
	End if
	$auth:=$options.auth
	If ($auth=Null)
		$auth:=New object("kind"; "none")
	End if
	This._send(this._frame("subscribe"; $auth; $id; $options))
	return $created

Function _frame($kind : Text; $auth : Object; $id : Text; $options : Object)->$frame : Object
	var $padding : Text
	var $i : Integer
	$padding:=""
	For ($i; 1; 512)
		$padding:=$padding+" "
	End for
	var $authJSON : Object
	$authJSON:=New object("kind"; $auth.kind)
	If ($auth.credentialsFile#Null)
		$authJSON.credentialsFile:=$auth.credentialsFile
	End if
	If ($auth.idToken#Null)
		$authJSON.idToken:=$auth.idToken
	End if
	If ($auth.expiresAt#Null)
		$authJSON.expiresAt:=$auth.expiresAt
	End if
	If ($auth.refresh#Null)
		$authJSON.refresh:=$auth.refresh
	End if
	If ($auth.refreshToken#Null)
		$authJSON.refreshToken:=$auth.refreshToken
	End if
	If ($auth.apiKey#Null)
		$authJSON.apiKey:=$auth.apiKey
	End if
	$frame:=New object("padding"; $padding; "protocol"; 1; "seq"; This._seq+1; "kind"; $kind; "subscription"; $id; "databaseURL"; $options.databaseURL; "path"; $options.path; "auth"; $authJSON; "materialize"; False; "allowEmulator"; False)
	If (Value type($options.materialize)=Is boolean)
		$frame.materialize:=$options.materialize
	End if
	If (Value type($options.allowEmulator)=Is boolean)
		$frame.allowEmulator:=$options.allowEmulator
	End if
	If ($options.reconnect#Null)
		$frame.reconnect:=$options.reconnect
	End if
	return $frame

Function unsubscribe($id : Text)->$result : Boolean
	If (This._subscriptions[$id]=Null)
		$result:=True
		return True
	End if
	OB REMOVE(This._subscriptions; $id)
	If (Not(This._failed) & Not(This._stopped))
		This._send(New object("protocol"; 1; "seq"; This._seq+1; "kind"; "unsubscribe"; "subscription"; $id))
	End if
	return True

Function stop()
	var $i : Integer
	If (This._stopped | This._failed)
		return
	End if
	This._stopped:=True
	If (This._ready)
		This._send(New object("protocol"; 1; "seq"; This._seq+1; "kind"; "stop"))
	End if
	If (This._worker#Null)
		This._worker.closeInput()
	End if
	This._notifyStatus(New object("subscription"; ""; "state"; "stopped"))

Function terminate()
	If (This._worker#Null)
		If (Not(This._worker.terminated))
			This._worker.terminate()
		End if
	End if
	This._stopped:=True
	This._ready:=False

Function _send($frame : Object)
	If ((This._worker=Null) | This._failed)
		return
	End if
	If (Not(This._ready) & ($frame.kind#"hello"))
		This._queue.push($frame)
		return
	End if
	This._seq:=$frame.seq
	This._sendObject($frame)

Function _sendObject($frame : Object)
	If (This._worker=Null)
		return
	End if
	This._worker.postMessage(JSON Stringify($frame)+Char(10))

Function _receive($data : Text)
	If ($data="")
		return
	End if
	This._buffer+= $data
	var $position : Integer
	var $line : Text
	Repeat
		$position:=Position(Char(10); This._buffer)
		If ($position<=0)
			break
		End if
		$line:=Substring(This._buffer; 1; $position-1)
		This._buffer:=Substring(This._buffer; $position+1)
		If ($line#"")
			This._handleLine($line)
		End if
	Until (False)

Function _handleLine($line : Text)
	var $previous : Text
	var $errors : Collection
	var CLI_LastErrors : Collection
	var $frame : Variant
	If (Length($line)>This._maxFrameBytes)
		This._fail("frame_too_large"; "Agent frame exceeds maxFrameBytes"; "")
		return
		return
	End if
	$previous:=Method called on error(ek local)
	CLI_LastErrors:=Null
	ON ERR CALL("_CaptureError"; ek local)
	$frame:=JSON Parse($line)
	ON ERR CALL($previous; ek local)
	$errors:=CLI_LastErrors
	CLI_LastErrors:=Null
	If (($errors#Null) | (Value type($frame)#Is object))
		This._fail("malformed_protocol"; "Agent frame is not a JSON object"; "")
		return
		return
	End if
	If ((Value type($frame.protocol)#Is real) & (Value type($frame.protocol)#Is longint))
		This._fail("malformed_protocol"; "Agent frame protocol is missing"; "")
		return
	End if
	If ($frame.protocol#1)
		This._fail("malformed_protocol"; "Agent frame protocol is not 1"; "")
		return
	End if
	If (Value type($frame.seq)#Is real) & (Value type($frame.seq)#Is longint)
		This._fail("malformed_protocol"; "Agent frame seq is missing"; "")
		return
	End if
	Case of
		: ($frame.kind="ready")
			If (This._ready | (This._seq#1))
				This._fail("malformed_protocol"; "Unexpected ready frame"; "")
				return
			End if
			If (Value type($frame.epoch)#Is text)
				This._fail("malformed_protocol"; "Agent epoch is missing"; "")
				return
			End if
			This._epoch:=$frame.epoch
			This._seq:=$frame.seq
			This._ready:=True
			For each ($queued; This._queue)
				This._send($queued)
			End for each
			This._queue:=New collection
			This._notifyStatus(New object("subscription"; ""; "state"; "ready"; "version"; $frame.version; "upstreamVersion"; $frame.upstreamVersion))
		: (This._ready & ($frame.kind="status"))
			This._acceptSeq($frame)
			If (This._failed)
				return
			End if
			var $subscription : cs.Subscription
			$subscription:=This._subscriptions[$frame.subscription]
			If ($subscription#Null)
				This._notifyStatus($frame)
			Else
				$subscription._receiveStatus($frame)
			End if
		: (This._ready & ($frame.kind="event"))
			This._acceptSeq($frame)
			If (This._failed)
				return
			End if
			var $subscription2 : cs.Subscription
			$subscription2:=This._subscriptions[$frame.subscription]
			If ($subscription2#Null)
				$subscription2._receiveEvent($frame)
			End if
		: (This._ready & ($frame.kind="error"))
			This._acceptSeq($frame)
			If (This._failed)
				return
			End if
			If ($frame.subscription#Null)
				This._notifyError($frame.error)
			Else
				var $subscription3 : cs.Subscription
				$subscription3:=This._subscriptions[$frame.subscription]
				If ($subscription3#Null)
					$subscription3._receiveError($frame.error)
				Else
					This._notifyError($frame.error)
				End if
			End if
		: (This._ready & ($frame.kind="authRefreshRequest"))
			This._acceptSeq($frame)
			If (This._failed)
				return
			End if
			This._handleAuthRefresh($frame)
		Else
			This._fail("malformed_protocol"; "Unknown or out-of-order agent frame kind"; "")
	End case

Function _acceptSeq($frame : Object)
	If ((This._epoch#"" ) & ($frame.epoch#This._epoch))
		This._fail("malformed_protocol"; "Agent epoch changed"; $frame.subscription)
		return
	End if
	If ($frame.seq#(This._seq+1))
		This._fail("malformed_protocol"; "Agent frame sequence gap"; $frame.subscription)
		return
	End if
	This._seq:=$frame.seq

Function _handleAuthRefresh($frame : Object)
	var $padding : Text
	var $i : Integer
	$padding:=""
	For ($i; 1; 512)
		$padding:=$padding+" "
	End for
	var $delegate : Object
	var $response : Object
	var $subscription : cs.Subscription
	$subscription:=This._subscriptions[$frame.subscription]
	$delegate:=Null
	If ($subscription#Null)
		$delegate:=$subscription._delegate
	End if
	If (Value type($delegate)=Is object)
		If (Value type($delegate.onAuthRefresh)=Is object)
			// Delegate callbacks are methods; invoke through a method on Subscription.
		End if
	End if
	$response:=New object("padding"; $padding; "protocol"; 1; "seq"; This._seq+1; "kind"; "authRefreshResult"; "requestId"; $frame.requestId)
	If ($subscription#Null)
		$response:=$subscription._makeAuthRefresh($frame)
	End if
	If ($response#Null)
		This._send($response)
	End if

Function _fail($code : Text; $message : Text; $subscription : Text)
	This._failed:=True
	This._buffer:=""
	This._notifyError(New object("code"; $code; "message"; $message))
	If (This._worker#Null)
		This._worker.terminate()
	End if

Function _notifyStatus($status : Object)
	If (This._delegate#Null)
		This._delegate.onStatus($status)
	End if

Function _notifyError($error : Object)
	If ($error=Null)
		$error:=New object("code"; "agent_failed"; "message"; "Realtime client failed")
	End if
	If (This._delegate#Null)
		This._delegate.onError($error)
	End if

Function _stderr($text : Text)

Function _workerError($errors : Collection)
	This._fail("agent_failed"; "Agent serve process reported an execution error"; "")

Function _terminated($worker : Object)
	If (Not(This._stopped) & Not(This._failed))
		This._failed:=True
		This._notifyError(New object("code"; "agent_failed"; "message"; "Agent serve process terminated unexpectedly"))
	End if

Function get subscriptionIDs()->$ids : Collection
	$ids:=OB Keys(This._subscriptions)

Function get ready()->$ready : Boolean
	$ready:=This._ready

Function get failed()->$failed : Boolean
	$failed:=This._failed

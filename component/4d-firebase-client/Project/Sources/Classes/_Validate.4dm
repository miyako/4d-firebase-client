Class constructor

Function project($value : Text)->$error : Object
	If (Not(Match regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$"; $value)))
		return New object("code"; "invalid_arguments"; "message"; "project must be a Firebase project ID")
	End if
	return Null

Function path($value : Text; $settings : Boolean)->$error : Object
	If (($value="") | (Substring($value; 1; 1)#"/"))
		return New object("code"; "invalid_arguments"; "message"; "path must start with /")
	End if
	If ($value="/")
		If ($settings)
			return New object("code"; "invalid_arguments"; "message"; "settings path must name a .read/.write setting")
		End if
		return Null
	End if
	If (Substring($value; Length($value); 1)="/")
		return New object("code"; "invalid_arguments"; "message"; "path must not have a trailing slash")
	End if
	var $segments : Collection
	$segments:=Split string(Substring($value; 2); "/")
	If ($segments.length>32)
		return New object("code"; "invalid_arguments"; "message"; "path depth exceeds 32")
	End if
	var $index; $i : Integer
	var $segment : Text
	var $last : Boolean
	For ($index; 0; $segments.length-1)
		$segment:=$segments[$index]
		$last:=($index=$segments.length-1)
		If (($segment="") | ($segment=".") | ($segment="..") | (Position("\\"; $segment)>0))
			return New object("code"; "invalid_arguments"; "message"; "path segment is forbidden")
		End if
		If (Length($segment)>768)
			return New object("code"; "invalid_arguments"; "message"; "path segment exceeds 768 bytes")
		End if
		If (Match regex("%[0-9A-Fa-f]{2}"; $segment))
			return New object("code"; "invalid_arguments"; "message"; "path segment contains percent-encoded input")
		End if
		If ($settings & $last & (Substring($segment; 1; 1)="."))
			If (($segment=".") | ($segment="..") | (Length($segment)<2))
				return New object("code"; "invalid_arguments"; "message"; "settings path segment is invalid")
			End if
			If (Position("$"; $segment)>0) | (Position("#"; $segment)>0) | (Position("["; $segment)>0) | (Position("]"; $segment)>0) | (Position("/"; $segment)>0)
				return New object("code"; "invalid_arguments"; "message"; "path segment contains a forbidden character")
			End if
		Else
			If (Position("."; $segment)>0) | (Position("$"; $segment)>0) | (Position("#"; $segment)>0) | (Position("["; $segment)>0) | (Position("]"; $segment)>0)
				return New object("code"; "invalid_arguments"; "message"; "path segment contains a forbidden character")
			End if
		End if
		For ($i; 1; Length($segment))
			If (Character code(Substring($segment; $i; 1))<32) | (Character code(Substring($segment; $i; 1))=127)
				return New object("code"; "invalid_arguments"; "message"; "path segment contains a control character")
			End if
		End for
	End for
	If ($settings)
		If (Substring($segments[$segments.length-1]; 1; 1)#".")
			return New object("code"; "invalid_arguments"; "message"; "settings path must end in a .setting segment")
		End if
	End if
	return Null

Function platform($value : Text)->$error : Object
	If (($value="IOS") | ($value="ANDROID") | ($value="WEB"))
		return Null
	End if
	return New object("code"; "invalid_arguments"; "message"; "platform must be IOS, ANDROID or WEB")

Function appId($appId : Text; $platform : Text)->$error : Object
	If (Not(Match regex("^1:[0-9]+:(ios|android|web):[0-9a-f]+$"; $appId)))
		return New object("code"; "invalid_arguments"; "message"; "appId must be a valid Firebase app ID")
	End if
	If (Match regex(":"+Lowercase($platform)+":"; $appId)=False)
		return New object("code"; "invalid_arguments"; "message"; "appId platform segment must match platform")
	End if
	return Null

Function account($value : Text)->$error : Object
	If ($value="")
		return Null
	End if
	If ((Length($value)>254) | (Split string($value; "@").length#2))
		return New object("code"; "invalid_arguments"; "message"; "account must be a single @-separated email-shaped string")
	End if
	If (Match regex("[[:space:][:cntrl:]]"; $value))
		return New object("code"; "invalid_arguments"; "message"; "account must not contain spaces or control characters")
	End if
	return Null

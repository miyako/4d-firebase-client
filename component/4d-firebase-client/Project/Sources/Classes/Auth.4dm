property context : cs._Context

Class constructor($target : Text; $options : Object)
	This.context:=cs._Context.new($target; $options)

Function export($outputFile : 4D.File; $options : Object)->$result : Object
	var $error : Object
	var $args : Object
	var $format : Text
	$format:="json"
	If (Not(OB Instance of($outputFile; 4D.File)))
		return New object("ok"; False; "command"; "auth.export"; "error"; New object("code"; "invalid_arguments"; "message"; "outputFile must be a 4D.File"); "stdout"; ""; "stderr"; "")
	End if
	$args:=New object("outputFile"; $outputFile.platformPath; "format"; $format)
	If ($options#Null)
		If ($options.format#Null)
			$args.format:=$options.format
		End if
		If ($options.overwrite#Null)
			$args.overwrite:=$options.overwrite
		End if
		If ($options.force#Null)
			$args.force:=$options.force
		End if
		If ($options.confirmProject#Null)
			$args.confirmProject:=$options.confirmProject
		End if
	End if
	$result:=This.context.invoke("auth.export"; $args; 300000)
	return $result

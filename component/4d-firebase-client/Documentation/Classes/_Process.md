# _Process (internal)

Generic SystemWorker adapter. Accepts only Text, File or Folder arguments,
quotes a command line explicitly (no shell), rejects embedded NUL, posts stdin,
reads stdout/stderr/exit status separately and re-reads a transient null exit
code for a bounded period. It contains no feature validation.

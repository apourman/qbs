# Serves the plain web files of the folder it runs in at port 8000: no list of a folder, nothing
# of Git's, and never a copy that a browser kept.
import http.server
import os
import sys


class Files(http.server.SimpleHTTPRequestHandler):
    def send_head(self):
        parts = os.path.relpath(self.translate_path(self.path)).split(os.sep)
        if any(part.lower() == ".git" for part in parts):
            return self.send_error(404)
        return super().send_head()

    def list_directory(self, path):
        self.send_error(404)

    def end_headers(self):
        self.send_header("Cache-Control", "no-store")
        super().end_headers()


if not os.path.isfile("index.html"):
    sys.exit("There is no index.html at the top of the project, so there is no page to open. A server of its own needs a command that starts it.")
http.server.ThreadingHTTPServer(("0.0.0.0", 8000), Files).serve_forever()

# Says which address the browser $1 was to open, and lets the answer from there in. The command waits
# for it at a port of localhost, which nothing outside reaches by itself, so what comes to that port
# from outside goes there.
set -eu
while [ ! -s "$1.link" ]; do sleep 0.1; done
cat "$1.link"
exec python3 -c '
import asyncio, socket, sys

port = int(sys.argv[1])

async def pour(source, to):
    try:
        while data := await source.read(65536):
            to.write(data)
            await to.drain()
    finally:
        to.close()

async def let_in(reader, writer):
    theirs, to = await asyncio.open_connection("127.0.0.1", port)
    await asyncio.gather(pour(reader, to), pour(theirs, writer), return_exceptions=True)

async def main():
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as way:
        way.connect(("192.0.2.1", 9))  # sends nothing, and says which address this sandbox has
        own = way.getsockname()[0]
    async with await asyncio.start_server(let_in, own, port) as server:
        await server.serve_forever()

asyncio.run(main())
' "$(sed -nE 's/.*(localhost|127\.0\.0\.1)(%3A|:)([0-9]+).*/\3/p' "$1.link")"

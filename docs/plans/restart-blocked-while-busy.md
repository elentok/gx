# Block the web Restart while work holds the shutdown

- [x] Server: list the blockers (mock checks, merges, agents being prepared), serve them on a cheap
      `GET /v1/restart/blockers` route with its CLI verb, and refuse `POST /v1/restart` while any
      exists. `gx server restart` stays as it is.
- [ ] Web: the Restart dialog asks for the blockers every few seconds, lists them in the note and
      keeps Restart off, with no override.

Note text:

> Restart is off while this work is running, because the server would wait for it to finish:
> • Mock check: gx:upload-files-impl/33
> The button turns on by itself when the work is done.

Other lines read `Merge: <epic>` and `Agent starting: <ticket>`.

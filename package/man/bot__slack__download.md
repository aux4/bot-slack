#### Description

Provide bot credentials, file.id, optional file.name and tmpDir. The worker receives a random local path. Downloads require files:read.

#### Usage

```sh
echo '{"file":{"id":"../bad"}}' | aux4 bot slack download
```

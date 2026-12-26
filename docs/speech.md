# Voices of the assistant

The assistant reads its answers aloud, on this PC: no text and no sound leave it. The
voices only speak French. With the interface in English, the assistant stays silent.

[sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) runs
[Pocket TTS](https://huggingface.co/kyutai/pocket-tts), a model of Kyutai that imitates
a voice from a recording of a few seconds. It runs on the processor.

## Install the voices

`tivilauncher-setup.exe` offers them. By hand, once per Windows account, not elevated
(120 MB to download, 200 MB on the disk):

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\install-speech.ps1
```

They go to `%LOCALAPPDATA%\TiviLauncher\speech`; delete that folder to remove them. Then
start TiviLauncher again. `-From <folder>` uses archives already downloaded.

## Use

Once installed, every answer is read. Settings > Voice of the assistant changes the
voice, which then says a sentence, or turns it off. The voice stops when the microphone
button is pressed, another question is asked, the screen is left or something starts.

The voice starts while the answer is still being written, one sentence at a time.
Numbers and units are written in words first (`internal/speech/text.go`), because the
model stumbles on them.

A process of its own speaks, `tivilauncher.exe --speak`, and ends with the answer: the
memory is given back, and a crash of the library leaves the home screen alone.

## Add a voice

Only imitate somebody who agrees: the terms of the model require it.

1. Record 10 to 15 s of clear speech, without noise or echo, as a mono WAV file.
2. Put it in `tools/voices`, and say in its `README.md` where it comes from.
3. Add its name to `Voices` in `internal/speech/speech.go`, and to `names` in
   `frontend/src/i18n/fr.ts` and `en.ts`.

To hear every installed voice, written as WAV files to an existing folder:

```powershell
go test ./internal/speech -run TestLive -v -live $env:LOCALAPPDATA\TiviLauncher\speech -out C:\an\existing\folder
```

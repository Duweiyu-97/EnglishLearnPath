# Local transcription benchmark audio

`launcher/benchmark.wav` contains the first 8 seconds of the public John F. Kennedy speech excerpt in `samples/jfk.wav` from whisper.cpp, commit `371b5a7561823ab2bb32142d2751e35e7534727b`.

Source: https://github.com/ggml-org/whisper.cpp/blob/371b5a7561823ab2bb32142d2751e35e7534727b/samples/jfk.wav

The speech is a United States federal government work in the public domain in the United States. The upstream software is MIT licensed; see the bundled Whisper notices. Only the WAV container was normalized and the excerpt shortened to 8 seconds, preserving 16 kHz mono PCM16 samples.

This fixed public fixture is embedded in the launcher. Calibration never reads practice recordings and never contacts a remote service.

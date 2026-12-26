// Sends a tenth of a second at a time, as 16-bit samples.
class Recorder extends AudioWorkletProcessor {
  piece = new Int16Array(1600);
  length = 0;

  process(inputs) {
    const sound = inputs[0]?.[0]; // absent while no microphone is connected
    for (const value of sound ?? []) {
      this.piece[this.length++] = Math.max(-1, Math.min(1, value)) * 32767;
      if (this.length === this.piece.length) {
        this.port.postMessage(this.piece);
        this.length = 0;
      }
    }
    return true;
  }
}
registerProcessor("recorder", Recorder);

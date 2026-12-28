// The streams are in Chromium, the other pages in WebKitGTK: what they tell each other goes
// through the program. This stands for the BroadcastChannel of link.ts, the only one here.
(() => {
  const token = new URLSearchParams(location.search).get("token") ?? "";
  const listeners = new Set();
  let socket;
  let ready = false;
  let waiting = [];
  const open = () => {
    socket = new WebSocket(`ws://${location.host}/words`);
    socket.onopen = () => {
      socket.send(token);
      ready = true;
      for (const word of waiting) socket.send(word);
      waiting = [];
    };
    socket.onmessage = ({ data }) => {
      const event = new MessageEvent("message", { data: JSON.parse(data) });
      for (const listener of [...listeners]) listener(event);
    };
    socket.onclose = () => {
      ready = false;
      setTimeout(open, 500);
    };
  };
  window.BroadcastChannel = class {
    postMessage(word) {
      const text = JSON.stringify(word);
      if (ready) socket.send(text);
      else waiting.push(text);
    }
    addEventListener(type, listener) {
      if (type === "message") listeners.add(listener);
    }
    removeEventListener(type, listener) {
      if (type === "message") listeners.delete(listener);
    }
    close() {}
  };
  open();
})();

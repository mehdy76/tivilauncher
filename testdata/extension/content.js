// Marks each page and frame, then those that the worker can reach.
document.documentElement.dataset.extension = "content";
chrome.runtime.sendMessage({ kind: "hello" }, (answer) => {
  document.documentElement.dataset.worker = answer ? JSON.stringify(answer) : String(chrome.runtime.lastError?.message);
});
chrome.runtime.onMessage.addListener((message) => {
  document.documentElement.dataset.told = message.kind;
});

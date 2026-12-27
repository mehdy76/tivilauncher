// Uses what the extensions about cookies need, to know whether WebView2 has it.
const seen = { installed: "", committed: 0 };
chrome.runtime.onInstalled.addListener(({ reason }) => { seen.installed = reason; });
chrome.webNavigation.onCommitted.addListener(() => { seen.committed++; });

async function tried(name, work, answer) {
  try {
    answer[name] = (await work()) ?? true;
  } catch (error) {
    answer[name] = String(error);
  }
}

chrome.runtime.onMessage.addListener((_, { tab, frameId }, reply) => {
  const target = { tabId: tab?.id, frameIds: [frameId] };
  const answer = { version: chrome.runtime.getManifest().version, ...seen };
  (async () => {
    await tried("css", () => chrome.scripting.insertCSS({ target, css: "#banner { display: none !important }" }), answer);
    await tried("main", () => chrome.scripting.executeScript({ target, world: "MAIN", func: () => window.fromPage }).then(([r]) => r.result), answer);
    await tried("local", () => chrome.storage.local.set({ a: 1 }), answer);
    await tried("session", () => chrome.storage.session.set({ a: 1 }), answer);
    await tried("tabs", () => chrome.tabs.query({}).then((tabs) => tabs.length), answer);
    await tried("tell", () => chrome.tabs.sendMessage(tab.id, { kind: "told" }, { frameId }), answer);
    await tried("rules", () => chrome.declarativeNetRequest.updateDynamicRules({
      removeRuleIds: [1],
      addRules: [{ id: 1, action: { type: "block" }, condition: { urlFilter: "/consent.js" } }],
    }), answer);
    reply(answer);
  })();
  return true;
});

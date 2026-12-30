import type { Messages } from "../i18n";
import type { Card, CastId, ScreenView, Snapshot } from "../types";

export const isCast = (screen: string): screen is CastId => screen === "airplay" || screen === "miracast";

/** What goes on, or what prevents it. */
function stateOf({ on, status, reason, percent }: Snapshot["cast"][CastId], { settings: { menu } }: Messages): { text: string; alert: boolean } {
  if (!on || !status) return { text: "", alert: false };
  if (status === "failed" || status === "missing") return { text: menu.castReasons[reason && reason !== "failed" ? reason : status], alert: true };
  return { text: status === "downloading" ? menu.castDownload(percent ?? 0) : menu.castStates[status], alert: false };
}

export function buildCastCard(card: Card, id: CastId, { cast }: Snapshot, t: Messages): Card {
  const { text, alert } = stateOf(cast[id], t);
  return { ...card, message: alert ? t.settings.menu.castStates.failed : text };
}

/** How to show a device on the TV. OK turns the receiver on or off. */
export function buildCast({ apps, cast }: Snapshot, id: CastId, t: Messages): ScreenView {
  const { on, asks, status } = cast[id];
  const { text, alert } = stateOf(cast[id], t);
  const words = t.cast;
  return {
    title: t.settings[id],
    hue: apps.find(({ view }) => view === id)?.hue ?? 190,
    note: alert ? text : "",
    panel: {
      title: on ? (alert ? t.settings.menu.castStates.failed : text) : words.title[id],
      text: on ? `${words.steps[id](cast.name)} ${asks ? words.asks : words.open}` : words.off[id],
      busy: status === "downloading" || status === "starting",
      action: { button: t.ok, label: on ? words.stop : words.start },
    },
  };
}

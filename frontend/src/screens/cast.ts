import type { Messages } from "../i18n";
import type { Card, CastId, CastReceiver, ScreenView, Snapshot } from "../types";

export const isCast = (screen: string): screen is CastId => screen === "airplay" || screen === "miracast";

/** It runs, but no device can see it. */
export const isUnseen = ({ status, reason }: CastReceiver): boolean => status === "waiting" && Boolean(reason);

/** Which sentence tells what prevents it. */
export const reasonOf = ({ status, reason }: CastReceiver) => (reason && reason !== "failed" ? reason : status === "missing" ? "missing" : "failed");

/** What goes on, or what prevents it. */
function stateOf(receiver: CastReceiver, { settings: { menu } }: Messages): { text: string; alert: boolean } {
  const { on, status, reason, percent } = receiver;
  if (!on || !status) return { text: "", alert: false };
  if (status === "failed" || status === "missing" || isUnseen(receiver)) return { text: menu.castReasons[reasonOf(receiver)], alert: true };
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
    note: "",
    panel: {
      title: on ? (alert ? t.settings.menu.castStates.failed : text) : words.title[id],
      text: alert ? text : on ? `${words.steps[id](cast.name)} ${asks ? words.asks : words.open}` : words.off[id],
      busy: status === "downloading" || status === "starting",
      action: { button: t.ok, label: on ? words.stop : words.start },
    },
  };
}

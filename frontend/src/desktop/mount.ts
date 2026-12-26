import "@fontsource-variable/schibsted-grotesk";
import type { Component } from "svelte";
import { mount } from "svelte";
import { languages, messagesFor, type Messages } from "../i18n";
import { applyTheme } from "../themes";
import "./desktop.css";

/** The language of Windows, when it is one of ours. */
export const systemLanguage = (): string => {
  const wanted = navigator.language.slice(0, 2);
  return Object.hasOwn(languages, wanted) ? wanted : "en";
};

export function show<P extends Record<string, unknown>>(page: Component<P>, language: string, theme: string, props: P): void {
  applyTheme(theme);
  setLanguage(messagesFor(language));
  mount(page, { target: document.getElementById("app")!, props });
}

export function setLanguage(t: Messages): void {
  document.documentElement.lang = t.locale;
}

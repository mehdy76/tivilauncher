import type { Overrides } from "../system";

const fr = {
  title: "Photos",
  count: (n: number) => (n > 1 ? `${n} photos` : `${n} photo`),
  /** HEIC photos, which cannot be shown. */
  skipped: (n: number) => (n > 1 ? `${n} photos HEIC non affichées` : `${n} photo HEIC non affichée`),
  noFolderTitle: "Aucun dossier de photos",
  noFolderText: "Sur le PC, ouvrez « Configurer TiviLauncher » dans le menu Démarrer, puis ajoutez vos dossiers à la partie « Photos ».",
  scanningTitle: "Lecture des dossiers…",
  unreachableTitle: "Les dossiers ne répondent pas",
  unreachableText: "Vérifiez que le disque est branché, ou que l’appareil du réseau est allumé.",
  emptyTitle: "Aucune photo",
  emptyText: "Les dossiers choisis ne contiennent ni JPEG, ni PNG, ni WebP.",
  retry: "Réessayer",
  play: "Diaporama",
  pause: "Pause",
  back: "Retour",
  previous: "Photo précédente",
  next: "Photo suivante",
};

export const linux: Overrides<PhotoTexts> = {
  noFolderText: "Sur le PC, ouvrez « Configurer TiviLauncher », puis ajoutez vos dossiers à la partie « Photos ».",
};

export default fr;
export type PhotoTexts = typeof fr;

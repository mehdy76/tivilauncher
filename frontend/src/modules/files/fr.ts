import type { Overrides } from "../../system";

const fr = {
  title: "Fichiers",
  drives: "Lecteurs",
  places: "Dossiers",
  favourites: "Favoris",
  away: "Lecteur absent",
  phones: "Téléphones associés : voir, recevoir, envoyer, renommer, supprimer",
  phonesCard: "Accès aux fichiers",
  allowed: { yes: "Autorisé", no: "Non autorisé" },
  allow: "Autoriser",
  forbid: "Ne plus autoriser",
  rename: "Renommer",
  newName: "Nouveau nom",
  ending: (ending: string) => `La fin « ${ending} » ne change pas.`,
  delete: "Supprimer",
  cancel: "Annuler",
  ask: {
    title: (name: string) => `Supprimer « ${name} » ?`,
    file: "Ce fichier ira dans la corbeille de Windows.",
    folder: "Ce dossier et tout son contenu iront dans la corbeille de Windows.",
    forever: "Ce disque n’a pas de corbeille pour cela : la suppression est définitive.",
    foreverButton: "Supprimer définitivement",
  },
  deleting: "Suppression…",
  renaming: "Changement du nom…",
  /** Why it was not done. */
  refused: {
    protected: "Windows ou vos programmes en ont besoin : il ne peut pas être modifié",
    exists: "Ce nom est déjà pris dans ce dossier",
    name: "Windows n’accepte pas ce nom",
    used: "Un programme s’en sert : fermez-le, puis réessayez",
    full: "Le disque est plein",
    denied: "Windows refuse cette modification",
    gone: "Il n’existe plus",
    unplugged: "Le lecteur n’est plus là",
    unreachable: "Le disque réseau est hors ligne",
    slow: "C’est long : l’opération continue, rouvrez le dossier dans un moment",
    failed: "Windows n’a pas pu le faire",
    permanent: "Il n’y a pas de corbeille pour cela",
  },
  add: "Mettre en favori",
  remove: "Retirer des favoris",
  place: { videos: "Vidéos", pictures: "Images", music: "Musique", downloads: "Téléchargements", documents: "Documents", desktop: "Bureau" },
  /** For a disk without a name. */
  drive: { fixed: "Disque local", removable: "Clé USB", network: "Disque réseau", optical: "Lecteur de disques", memory: "Disque mémoire" },
  free: (free: string, total: string) => `${free} libres sur ${total}`,
  asking: "Lecture…",
  /** The drive of Linux that has no letter nor name. */
  homeFolder: "Dossier personnel",
  /** Of a drive, in a few words. */
  state: { ready: "", denied: "Accès refusé", gone: "Vide", unplugged: "Vide", unreachable: "Hors ligne", slow: "Ne répond pas", failed: "Illisible" },
  kind: {
    folder: "Dossier", picture: "Image", video: "Vidéo", music: "Musique", subtitle: "Sous-titres", document: "Document", archive: "Archive",
    program: "Programme", other: "Fichier",
  },
  folders: (n: string, one: boolean) => (one ? "1 dossier" : `${n} dossiers`),
  files: (n: string, one: boolean) => (one ? "1 fichier" : `${n} fichiers`),
  cut: (n: string) => `Seuls ${n} éléments s’affichent`,
  units: ["o", "Ko", "Mo", "Go", "To"],
  details: "Détails",
  play: "Lire",
  notPlayed: "Cette vidéo n’a pas pu s’ouvrir",
  close: "Fermer",
  options: "Trier et options",
  position: (at: string, count: string) => `${at} sur ${count}`,
  size: "Taille",
  modified: "Modifié",
  where: "Emplacement",
  sort: "Trier par",
  sorts: { name: "Nom", date: "Date", size: "Taille", kind: "Type" },
  /** The usual way, then the other one. */
  ways: { name: ["A à Z", "Z à A"], date: ["Récents d’abord", "Anciens d’abord"], size: ["Gros d’abord", "Petits d’abord"], kind: ["A à Z", "Z à A"] },
  order: (by: string, way: string) => `${by} : ${way}`,
  hidden: "Fichiers cachés",
  shown: { yes: "Affichés", no: "Masqués" },
  opening: (name: string) => `Ouverture de « ${name} »…`,
  waiting: "Ce disque met du temps à répondre. Retour pour ne plus attendre.",
  empty: "Ce dossier est vide",
  emptyText: "Appuyez sur Retour pour remonter.",
  onlyHidden: (n: string, one: boolean) => (one ? "Il contient 1 élément caché." : `Il contient ${n} éléments cachés.`),
  show: "Afficher les fichiers cachés",
  toStart: "Voir les lecteurs",
  startFailed: "Les lecteurs ne s’affichent pas",
  problems: {
    denied: { title: "Windows refuse l’accès", text: "Ce dossier est réservé à un autre compte ou au système. Retour pour remonter." },
    gone: { title: "Ce dossier n’existe plus", text: "Il a été déplacé ou supprimé. Retour pour remonter." },
    unplugged: { title: "Le lecteur n’est plus là", text: "Rebranchez-le : le dossier se rouvrira tout seul." },
    unreachable: { title: "Le disque réseau est hors ligne", text: "Vérifiez que l’appareil qui le partage est allumé, puis réessayez." },
    slow: { title: "Le disque ne répond pas", text: "Il est peut-être en veille ou déconnecté. Réessayez dans un instant." },
    failed: { title: "Ce dossier est illisible", text: "Windows n’a pas pu le lire. Le disque est peut-être abîmé." },
  },
};

export type FilesTexts = typeof fr;

export const linux: Overrides<FilesTexts> = {
  ask: { file: "Ce fichier ira dans la corbeille.", folder: "Ce dossier et tout son contenu iront dans la corbeille." },
  refused: {
    protected: "Le système ou vos programmes en ont besoin : il ne peut pas être modifié",
    name: "Ce nom n’est pas accepté sur ce disque",
    denied: "Le système refuse cette modification",
    failed: "Le système n’a pas pu le faire",
  },
  problems: {
    denied: { title: "Accès refusé" },
    failed: { text: "Le système n’a pas pu le lire. Le disque est peut-être abîmé." },
  },
};

export default fr;

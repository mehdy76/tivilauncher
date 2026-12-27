# TiviLauncher : un cadre avec des extensions ?

Proposition, avec un essai réel sur la météo. **Avis : oui, mais par étapes, et sans
ouvrir le code à d'autres développeurs pour l'instant.**

## Aujourd'hui

Chaque service est cité par son nom dans tout le programme. Fichiers de code qui le
nomment, en dehors des siens et des tests : Twitch 53, Jellyfin 41, YouTube 39, météo 30.

| Ajout (historique git) | Fichiers existants modifiés | Fichiers nouveaux |
|---|---|---|
| Statistiques (`c40af70`) | 13 | 22 |
| Actualités (`f61d191`, après un commit préparatoire qui en modifie 9) | 13 | 24 |

Ce sont presque toujours les mêmes : `launcher_windows.go`, `App.svelte`, `types.ts`,
`backend.ts`, `build.ts`, `dev.ts`, les textes français et anglais, la configuration.
Deux ajouts en même temps se gênent donc à coup sûr.

## La cible

```
 Télécommande, voix, téléphone
              |
 +------------v--------------------------------------------+
 | CŒUR : accueil, thèmes, réglages, voix, assistant,      |
 |        fenêtres, secrets, mises à jour                  |
 +-----+------------------+----------------------+---------+
       | contrat          | fichier lu           | JSON, étape 3
 +-----v------+    +------v-------+    +---------v---------+
 | 1. Modules |    | 2. Fiches    |    | 3. Programmes     |
 | internes   |    | site, flux,  |    | séparés : données |
 | Go + Svelte|    | application  |    | sans écran        |
 +------------+    +--------------+    +-------------------+
```

**Go** (`internal/module`) : `Module` donne l'identifiant, le nom, la teinte, les écrans,
les réglages, les phrases dites et `New`. Le service qui tourne a quatre méthodes :
`Run`, `State` (ce que la page montre), `Call` (ce que ses écrans demandent) et `Tool`
(pour l'assistant). Il reçoit un `Host` : journal, langue, ses réglages, rien d'autre.

**Svelte** (`frontend/src/modules/module.ts`) : icône, carte de la tuile, résumé en haut
de l'accueil, ligne de réglage, faits et suggestion pour l'assistant, page (touches et
souris) et composant des écrans.

Un module peut aussi donner des rangées à Discover, comme qBittorrent et Seerr. La page les
place et retient celles que l'utilisateur a éteintes.

La ligne de réglage est facultative. Un service qui échange des fichiers avec les
téléphones, comme Fichiers, a deux méthodes de plus (`Exchanger` : `Give` et `Take`).

## Ce que l'essai a donné

| Météo | Avant | Après |
|---|---|---|
| Fichiers du cœur qui la nomment | 30 | 2 listes* |
| Lignes de code, tout le projet | 58 231 | 58 821 (**+590**) |
| dont le contrat et son branchement | 0 | 255 |
| dont la météo | 1 354 | 2 155 |
| Lignes de tests | 17 489 | 17 738 |
| Fichiers existants à modifier pour ajouter un module | environ 13 | **2 listes + 2 tests** |

\* Il reste « Météo France » dans la liste des sites que la voix connaît : c'est un site.

Le dernier chiffre vient d'un faux module « Marées » (tuile, écran, réglage), ajouté puis
retiré. Il ne compte pas la documentation. Le code n'a donc pas diminué : il est rangé.
Les réglages enregistrés gardent la même forme, et 38 captures avant/après sont identiques.

Ce qui n'entre pas bien :

- **Deux listes**, une en Go et une en Svelte : rien ne vérifie qu'elles s'accordent.
- **Les réglages** : tous les programmes les lisent, donc tous embarquent maintenant les
  modules. `tivilauncher-bridge` passe de 6,7 à 9,1 Mo. À corriger avant un deuxième
  module, en séparant la description du module de son service.
- **La ligne de saisie** (clavier, téléphone, dictée) reste au cœur, qui la prête.
- **Le haut de l'accueil** n'a qu'une place : le premier module qui a quelque chose la prend.
- **Le contrat est taillé pour la météo** : réglage et outil y sont obligatoires. Un module
  sans l'un des deux demandera de les rendre facultatifs.

## Les étapes

| Étape | Coût | Risque |
|---|---|---|
| 1. Modules internes | Faible pour un nouveau module. Élevé pour déplacer Twitch, YouTube ou Jellyfin : 39 à 53 fichiers chacun, avec comptes et rangées de Découvrir. | Casser ce qui marche sans que l'utilisateur y gagne. |
| 2. Fiches sans code | Faible : `launcher.json` accepte déjà un site ou un programme, et les actualités un flux. Manquent un fichier par ajout, son icône et un écran pour l'accepter. | Une fiche peut lancer un programme : montrer lequel et demander avant. |
| 3. Programmes séparés | Élevé et permanent : protocole, droits, signature, documentation, aide aux auteurs. | Sécurité, et un contrat qu'on ne peut plus changer librement. |

**Étape 3, si un besoin réel apparaît**

- *Protocole* : TiviLauncher lance le programme et lui parle en JSON, une ligne par
  message, sur l'entrée et la sortie standard. Pas de port réseau. L'extension répond à
  « catalogue », « détail », « recherche » ; TiviLauncher dessine. Délai court, puis arrêt.
- *Droits* : écrits dans la fiche (sites contactés, lecture d'une adresse) et acceptés sur
  la TV. Attention : un programme Windows ordinaire peut les ignorer. Ils ne valent que
  dans un bac à sable (AppContainer), à essayer avant toute promesse.
- *Versions* : un numéro de protocole annoncé au démarrage. TiviLauncher accepte le
  courant et le précédent, et refuse les autres avec un message clair.
- *Signature* : chaque version signée par son auteur, clé retenue à l'installation. Une
  mise à jour signée autrement est refusée. Cela prouve l'origine, pas l'honnêteté.
- *Comptes* : l'extension ne les voit jamais. Un jeton donne tout le compte, ne se reprend
  pas une fois copié, et l'utilisateur ne verrait pas la fuite. Si un compte est
  nécessaire, le cœur fait lui-même la requête vers un site autorisé et ne rend que la
  réponse, sans le jeton.

## Ce qui reste interne

- **Le lecteur Twitch** : ses fenêtres, la publicité et le multi-écran tiennent à Windows
  et à la page de Twitch. Aucun contrat simple ne les décrit.
- **La voix** : un seul micro, et un seul arbitre entre les ordres. Un module donne ses
  phrases, il n'écoute jamais.
- **Les secrets** : jetons et clés restent chiffrés dans le cœur.
- Aussi : télécommande, fenêtres, mises à jour, installation.

## Recommandation

**Le plus petit pas utile : garder ce contrat pour la prochaine application ajoutée, et ne
rien déplacer d'autre.** Avant elle, alléger `bridge` comme dit plus haut. Si elle
s'ajoute sans tordre le contrat, faire l'étape 2, la seule que l'utilisateur verra.

Ne pas déplacer Twitch, YouTube et Jellyfin pour le principe. Ne pas commencer l'étape 3
tant que personne ne demande à écrire une extension. Et si aucune application nouvelle
n'est prévue, jeter cet essai est raisonnable : il coûte 590 lignes et ne change rien à
l'écran.

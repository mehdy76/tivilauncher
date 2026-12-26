# Identité de TiviLauncher

Trois portes de l'écran d'accueil, celle du milieu ouverte et éclairée : un T.

- `logo/` : horizontal, vertical et symbole seul. Sans suffixe, pour fond sombre ;
  `-fond-clair` ; `-mono-clair` et `-mono-sombre` en une couleur. Le nom est vectorisé.
- `icone/` : `tivilauncher.ico` (16 à 256 px) et les PNG. Jusqu'à 48 px, le symbole
  est plus grand dans le cadre (`icone-petite.svg`).
- `trame/` : `rideau`, un grand fond ; `emboitee`, un motif qui se répète
  (`-tuile.svg`), fait du logo droit et retourné.

Zone libre autour du logo : 28 % de la hauteur du symbole. Une seule porte
éclairée par image. Pas de trame derrière un texte courant.

| Couleur | Valeur |
| --- | --- |
| Rouge | `#be2e31` |
| Violet | `#a876f2` |
| Prune | `#9c3280` |
| Encre | `#f1eee6` |
| Nuit | `#040306` |

# MediaHub

Vue unique sur la vie des médias du foyer : ce qui est demandé, ce qui arrive, ce qui bloque et ce qui dort.

## Language

**Média**:
Un film ou une série, dans la bibliothèque ou demandé.
_Avoid_: item, contenu

**Demande**:
Le souhait d'un proche d'obtenir un média, exprimé dans Seerr.
_Avoid_: requête, ticket

**Demande à valider**:
Une demande que personne n'a encore approuvée ni refusée.

**Demande en route**:
Une demande approuvée depuis un jour au plus, ou dont le média n'est pas encore sorti.

**Demande en retard**:
Une demande approuvée depuis plus d'un jour, dont le média est sorti mais toujours absent de la bibliothèque.
_Avoid_: bloquée, manquante

**Ajout**:
L'arrivée d'un film ou d'un épisode dans la bibliothèque. Le remplacement d'un fichier par une meilleure version n'est pas un ajout.
_Avoid_: import, téléchargement

**Média endormi**:
Un média présent depuis plus d'un mois que personne n'a jamais lancé.
_Avoid_: non vu, oublié

**Résumé**:
Le message Discord du matin ou du soir. Celui du dimanche soir ajoute les demandes en retard et les médias endormis.
_Avoid_: newsletter, notification

**Ménage**:
L'inventaire de ce qui pourrait être supprimé. Il ne supprime jamais rien.
_Avoid_: nettoyage, purge

**Simulation**:
Le mode où une action est consignée sans être transmise à l'application visée.
_Avoid_: test, dry-run (dans l'interface)

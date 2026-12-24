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

**Téléchargement**:
Un fichier en cours d'arrivée, demandé par Radarr ou Sonarr et pris en charge par le client de téléchargement. Il devient un ajout une fois entré dans la bibliothèque.
_Avoid_: torrent, file d'attente, queue

**Téléchargement bloqué**:
Un téléchargement qui n'avancera plus sans intervention : en erreur, à l'arrêt, ou terminé mais refusé à l'entrée de la bibliothèque.
_Avoid_: demande en retard (qui porte sur une demande, pas sur un fichier)

**Client de téléchargement**:
L'application qui récupère les fichiers pour Radarr et Sonarr.
_Avoid_: client torrent, debrid

**Version**:
Un fichier proposé pour un média par une source, avec sa qualité, sa langue et sa taille.
_Avoid_: release, résultat

**Réparation**:
L'action qui lève la cause d'une demande en retard ou d'un téléchargement bloqué : retransmettre, suivre une saison, chercher, choisir une version.
_Avoid_: correction, fix

**Résumé**:
Le message Discord du matin ou du soir. Celui du dimanche soir ajoute les demandes en retard et les médias endormis.
_Avoid_: newsletter, notification

**Vue**:
Un des écrans du dashboard, consacré à un seul sujet.
_Avoid_: page, onglet

**Ménage**:
La vue qui inventorie ce qui pourrait être supprimé. Rien n'y est jamais supprimé, même en mode réel.
_Avoid_: nettoyage, purge

**Partant**:
Un média que l'on a désigné dans le Ménage pour une suppression future. Le désigner ne supprime rien.
_Avoid_: supprimé, candidat

**Simulation**:
Le mode où une action est consignée sans être transmise à l'application visée.
_Avoid_: test, dry-run (dans l'interface)

**Mode réel**:
Le mode où les actions sont transmises aux applications. Les suppressions en sont exclues et restent en simulation.
_Avoid_: production, live

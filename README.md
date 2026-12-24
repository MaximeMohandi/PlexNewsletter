# MediaHub

Un dashboard et des résumés Discord pour suivre Radarr, Sonarr, Seerr et Tautulli : demandes à valider ou en retard, ajouts, médias jamais lancés, espace disque.

## Démarrer

```sh
docker compose up -d --build
```

Ouvrir http://localhost:8787, puis **Réglages** : adresses et clés API des applications, webhooks Discord, horaires, délais et simulation. Tout est enregistré dans `config.json`, dans le volume `/data`.

En simulation (par défaut), approuver, refuser ou chercher est consigné dans le journal, sans rien transmettre aux applications.

## Résumés Discord

Matin et soir : nouvelles demandes et ajouts. Dimanche soir : en plus, demandes en retard et médias endormis, sans répéter un élément avant 30 jours. Rien à dire, aucun message. Dès qu'un webhook est enregistré, les résumés partent vraiment, même en simulation.

## Limites connues

- Tautulli ne connaît que les lectures faites depuis son installation. MediaHub lui demande une fois par jour de relire l'inventaire de Plex, même en simulation : seul le cache de Tautulli change.
- Les demandes 4K ne sont pas distinguées des autres.
- Aucun mot de passe : toute personne sur le réseau peut voir le dashboard, changer les réglages et, hors simulation, agir. MediaHub refuse les noms de domaine publics. Ne pas l'exposer sur Internet.
- Les clés API et les webhooks sont en clair dans `config.json`, lisible par le seul utilisateur du conteneur. L'interface ne les réaffiche jamais.

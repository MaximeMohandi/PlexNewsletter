# MediaHub : instructions d'agent

Finalité : `README.md`. Langage : `GLOSSARY.md`, à employer tel quel. Régime : production.

- Serveur Go, bibliothèque standard seulement. État (`state.json`) et réglages (`config.json`) dans `DATA_DIR`. Interface Svelte dans `web/`, embarquée dans le binaire.
- **Toute écriture vers une application passe par `Client.write` (`sources.go`)**, seul endroit où la simulation est appliquée. Ne jamais la contourner.
- **Les suppressions restent en simulation même en mode réel**, y compris retirer un téléchargement de Radarr ou Sonarr. Les activer est une décision de l'Imperator.
- Tout réglage passe par l'interface. Variables d'environnement réservées au conteneur : `TZ`, `PUID`, `PGID`, `PORT`, `DATA_DIR`.
- Pas de mot de passe (décision de l'Imperator). En contrepartie, à conserver : secrets jamais renvoyés, clé redemandée si l'adresse change, hôtes publics et requêtes d'autres sites refusés.
- Les clés API et les webhooks ne doivent apparaître ni dans une erreur, ni dans un journal, ni dans une réponse HTTP.
- Dépôt public : aucun secret, aucune donnée réelle dans les tests.

Commandes :

```sh
go vet ./... && go test ./...
(cd web && npm ci && npm run build)   # avant `go build`, pour embarquer l'interface
go run ./cmd/fake                     # faux services sur 127.0.0.1:8788, clé cle-de-test
docker compose up -d --build
```

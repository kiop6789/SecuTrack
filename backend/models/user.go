package models

// Roles autorisés :
//   - Admin : tout (création, modification, suppression, export, lecture)
//   - RSSI  : pilotage des incidents (création, modification, suppression, export, lecture)
//   - DSI   : consultation et export uniquement
var Roles = []string{"Admin", "RSSI", "DSI"}

// User est un compte de connexion.
// Le hash du mot de passe n'est volontairement pas dans cette structure :
// il ne peut donc jamais partir dans une réponse JSON.
type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

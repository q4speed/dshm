package domain

// Profile is visible only to the owner of the authenticated session.
type Profile struct {
	DisplayName  string `json:"displayName"`
	Email        string `json:"email"`
	PendingEmail string `json:"pendingEmail"`
	Revision     int64  `json:"revision"`
}

func (r Record) Profile() Profile {
	return Profile{DisplayName: r.DisplayName, Email: r.Email, PendingEmail: r.PendingEmail, Revision: r.Revision}
}

type ProfilePatch struct {
	DisplayName     *string `json:"displayName"`
	Email           string  `json:"email"`
	Code            string  `json:"code"`
	CurrentPassword string  `json:"currentPassword"`
}

// ProfileChange is an internal command. No plaintext credentials reach the repository.
type ProfileChange struct {
	Revision     int64
	DisplayName  string
	Verification *Challenge
}

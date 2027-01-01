package api

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/assistant"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/sirupsen/logrus"
)

// assistantAsk is what the program put in the address it opened (RFC 6749, 4.1.1).
type assistantAsk struct {
	ResponseType string `form:"response_type" json:"response_type"`
	ClientID     string `form:"client_id" json:"client_id"`
	RedirectURI  string `form:"redirect_uri" json:"redirect_uri"`
	Challenge    string `form:"code_challenge" json:"code_challenge"`
	Method       string `form:"code_challenge_method" json:"code_challenge_method"`
	State        string `form:"state" json:"state"`
	Resource     string `form:"resource" json:"resource"`
}

// checkAsk finds who is asking. Until the address to answer at is known to be theirs, a mistake
// is told to the person and never sent there.
func (r consoleRoutes) checkAsk(c *gin.Context, ask assistantAsk) (client *assistant.Client, back *url.URL, ok bool) {
	client, err := r.assistants.clients.Find(c.Request.Context(), ask.ClientID)
	switch {
	case errors.Is(err, assistant.ErrUnknownClient):
		respondCode(c, apierror.ErrConAssistantUnknown, assistant.ErrUnknownClient.Error(), nil)
		return nil, nil, false
	case err != nil:
		logrus.WithError(err).WithField("client_id", ask.ClientID).Warn("assistant: its description could not be read")
		respondCode(c, apierror.ErrConAssistantUnreachable, assistant.ErrClientUnreachable.Error(), nil)
		return nil, nil, false
	}
	back, err = url.Parse(ask.RedirectURI)
	if err != nil || !client.Accepts(ask.RedirectURI) {
		respondCode(c, apierror.ErrConAssistantUnknown, "redirect_uri is not an address this assistant publishes", nil)
		return nil, nil, false
	}
	return client, back, true
}

// wrong is the error the protocol has for what was asked, if anything is.
func (r consoleRoutes) wrong(ask assistantAsk) string {
	switch {
	case ask.ResponseType != "code":
		return "unsupported_response_type"
	case ask.Method != "S256" || !consoleauth.ValidChallenge(ask.Challenge):
		return "invalid_request"
	case ask.Resource != "" && !r.assistants.isResource(ask.Resource):
		return "invalid_target"
	}
	return ""
}

// answerAt is the address that takes the person back to the program.
func (r consoleRoutes) answerAt(back *url.URL, ask assistantAsk, name, value string) string {
	to := *back
	query := to.Query()
	query.Set(name, value)
	query.Set("iss", r.assistants.issuer)
	if ask.State != "" {
		query.Set("state", ask.State)
	}
	to.RawQuery = query.Encode()
	return to.String()
}

// GetAssistantRequest says who is asking, for the page where somebody decides.
func (r consoleRoutes) GetAssistantRequest(c *gin.Context) {
	if _, ok := requireSession(c); !ok || !r.requireAssistants(c) {
		return
	}
	var ask assistantAsk
	if err := c.ShouldBindQuery(&ask); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, "the address is not the expected one", nil)
		return
	}
	client, back, ok := r.checkAsk(c, ask)
	if !ok {
		return
	}
	answer := gin.H{"name": client.Name, "host": client.Host, "returns_to": back.Host, "local": assistant.IsLocal(back)}
	if code := r.wrong(ask); code != "" {
		answer["redirect_to"] = r.answerAt(back, ask, "error", code)
	}
	c.JSON(http.StatusOK, answer)
}

// AnswerAssistantRequest connects the assistant, or tells it no.
func (r consoleRoutes) AnswerAssistantRequest(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok || !r.requireAssistants(c) {
		return
	}
	var req struct {
		assistantAsk
		Allow bool `json:"allow"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	client, back, ok := r.checkAsk(c, req.assistantAsk)
	if !ok {
		return
	}
	if code := r.wrong(req.assistantAsk); code != "" || !req.Allow {
		notAudited(c)
		if code == "" {
			code = "access_denied"
		}
		c.JSON(http.StatusOK, gin.H{"redirect_to": r.answerAt(back, req.assistantAsk, "error", code)})
		return
	}
	code, err := r.console.ConnectAssistant(c.Request.Context(), active, consoleauth.AssistantRequest{
		ClientID: client.ID, Name: client.Name, RedirectURI: req.RedirectURI, Challenge: req.Challenge})
	if errors.Is(err, consoleauth.ErrNoSession) {
		respondCode(c, apierror.ErrAuthSessionExpired, "sign in to the console again", nil)
		return
	}
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	audited(c, "", client.Name)
	c.JSON(http.StatusOK, gin.H{"redirect_to": r.answerAt(back, req.assistantAsk, "code", code)})
}

// ListConsoleAssistants lists what is connected: everything for an owner, one's own for others.
func (r consoleRoutes) ListConsoleAssistants(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok {
		return
	}
	if r.assistants == nil {
		c.JSON(http.StatusOK, gin.H{"enabled": false, "address": "", "assistants": []string{}})
		return
	}
	list, err := r.console.Assistants(c.Request.Context(), active.User)
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": true, "address": r.assistants.address(), "assistants": list})
}

// DisconnectConsoleAssistant ends a connection at once.
func (r consoleRoutes) DisconnectConsoleAssistant(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok {
		return
	}
	gone, err := r.console.DisconnectAssistant(c.Request.Context(), active.User, c.Param("id"))
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	person := ""
	if gone.UserID != active.User.ID {
		person = gone.Person
	}
	audited(c, gone.ID, gone.Name, "connected_by", person)
	c.Status(http.StatusNoContent)
}

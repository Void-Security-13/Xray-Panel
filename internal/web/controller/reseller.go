package controller

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/reseller"
	"github.com/mhsanaei/3x-ui/v3/internal/web/middleware"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"

	"github.com/gin-gonic/gin"
)

func bearerToken(c *gin.Context) (string, bool) {
	return strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
}

// NewResellerController mounts the reseller pages. The admin routes accept a
// panel session only, never an API token.
func NewResellerController(g *gin.RouterGroup) {
	csrf := middleware.CSRFMiddleware()
	limit := func(c *gin.Context) { c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10) }

	// A bearer request is authenticated by its token alone, never by the
	// cookie, so it needs no CSRF token.
	csrfUnlessBearer := func(c *gin.Context) {
		if _, ok := bearerToken(c); !ok {
			csrf(c)
		}
	}

	r := g.Group("/reseller")
	r.GET("/", func(c *gin.Context) { serveDistPage(c, "reseller.html") })
	r.POST("/login", limit, csrf, resellerLogin)
	r.POST("/logout", csrf, resellerLogout)
	r.GET("/me", resellerMe)
	r.POST("/token", csrf, resellerNewToken)
	r.POST("/token/revoke", csrf, resellerRevokeToken)

	clients := &resellerClients{}
	r.GET("/clients", clients.list)
	r.GET("/clients/links/:id", clients.links)
	r.POST("/clients/add", limit, csrfUnlessBearer, clients.add)
	r.POST("/clients/update/:id", limit, csrfUnlessBearer, clients.update)
	r.POST("/clients/del/:id", csrfUnlessBearer, clients.del)
	r.POST("/clients/reset/:id", csrfUnlessBearer, clients.reset)

	mountResellerPanel(r, clients)

	base := &BaseController{}
	r.GET("/admin", base.checkLogin, func(c *gin.Context) {
		c.Redirect(http.StatusFound, c.GetString("base_path")+"panel/reseller")
	})
	admin := r.Group("/admin/api", base.checkLogin, csrf)
	admin.GET("/list", resellerList)
	admin.GET("/multipliers", func(c *gin.Context) {
		rows, err := service.ListInboundFactors()
		reply(c, rows, err)
	})
	admin.POST("/multipliers", limit, clients.setMultiplier)
	admin.POST("/add", limit, resellerAdd)
	admin.POST("/update/:id", limit, resellerUpdate)
	admin.POST("/del/:id", clients.deleteReseller)
}

func reply(c *gin.Context, obj any, err error) {
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "obj": obj})
}

func resellerLogin(c *gin.Context) {
	var form struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&form); err != nil || form.Username == "" || len(form.Username) > 32 {
		reply(c, nil, reseller.ErrCredentials)
		return
	}
	ip, key := getRemoteIp(c), "reseller:"+form.Username
	if _, ok := defaultLoginLimiter.allow(ip, key); !ok {
		reply(c, nil, reseller.ErrCredentials)
		return
	}
	row, err := reseller.Authenticate(form.Username, form.Password)
	if err != nil {
		defaultLoginLimiter.registerFailure(ip, key)
		logger.Warningf("failed reseller login: username=%q, IP=%q", form.Username, ip)
		reply(c, nil, err)
		return
	}
	defaultLoginLimiter.registerSuccess(ip, key)
	reply(c, nil, session.SetReseller(c, row.Id, row.LoginEpoch))
}

func resellerLogout(c *gin.Context) {
	reply(c, nil, session.ClearSession(c))
}

// currentReseller re-reads the row on every request, so disabling or deleting
// an account takes effect at once.
func currentReseller(c *gin.Context) *model.Reseller {
	if token, ok := bearerToken(c); ok {
		row, err := reseller.ByToken(token)
		if err != nil {
			return nil
		}
		return row
	}
	return sessionReseller(c)
}

// sessionReseller is the reseller signed in with a password, not with a token.
func sessionReseller(c *gin.Context) *model.Reseller {
	id, epoch, ok := session.Reseller(c)
	if !ok {
		return nil
	}
	row, err := reseller.Get(id)
	if err != nil || !row.Enable || row.LoginEpoch != epoch {
		return nil
	}
	return row
}

// inboundOptions is what the client form needs to know about each inbound.
func inboundOptions() ([]service.InboundOption, error) {
	var ids []int
	if err := database.GetDB().Model(&model.Inbound{}).Distinct().Pluck("user_id", &ids).Error; err != nil {
		return nil, err
	}
	out := []service.InboundOption{}
	for _, id := range ids {
		options, err := (&service.InboundService{}).GetInboundOptions(id)
		if err != nil {
			return nil, err
		}
		out = append(out, options...)
	}
	return out, nil
}

func resellerMe(c *gin.Context) {
	row := currentReseller(c)
	if row == nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	all, err := inboundOptions()
	account := reseller.AccountOf(row)
	allowed := []service.InboundOption{}
	for _, in := range all {
		if account.CanUse(in.Id) {
			allowed = append(allowed, in)
		}
	}
	reply(c, gin.H{"hasToken": row.TokenHash != "", "account": row, "active": account.Active(time.Now()), "inbounds": allowed}, err)
}

// resellerSummary is a reseller together with what its clients add up to.
type resellerSummary struct {
	model.Reseller
	SharePassword  string `json:"password"`
	Clients        int    `json:"clients"`
	ActiveClients  int    `json:"activeClients"`
	OnlineClients  int    `json:"onlineClients"`
	AllocatedBytes int64  `json:"allocatedBytes"`
}

func summarize(accounts []model.Reseller, online []string) ([]resellerSummary, error) {
	out := make([]resellerSummary, 0, len(accounts))
	for _, account := range accounts {
		clients, err := reseller.Clients(account.Id)
		if err != nil {
			return nil, err
		}
		row := resellerSummary{Reseller: account, SharePassword: account.PasswordPlain, Clients: len(clients)}
		for _, client := range clients {
			if client.Enable {
				row.ActiveClients++
			}
			if slices.Contains(online, client.Email) {
				row.OnlineClients++
			}
			row.AllocatedBytes += client.TotalBytes
		}
		out = append(out, row)
	}
	return out, nil
}

func resellerList(c *gin.Context) {
	accounts, err := reseller.List()
	if err != nil {
		reply(c, nil, err)
		return
	}
	rows, err := summarize(accounts, (&service.InboundService{}).GetOnlineClients())
	if err != nil {
		reply(c, nil, err)
		return
	}
	inbounds, err := inboundOptions()
	reply(c, gin.H{"resellers": rows, "inbounds": inbounds}, err)
}

func resellerAdd(c *gin.Context) {
	var in reseller.Input
	if err := c.ShouldBindJSON(&in); err != nil {
		reply(c, nil, err)
		return
	}
	_, err := reseller.Create(in)
	reply(c, nil, err)
}

func resellerUpdate(c *gin.Context) {
	var in reseller.Input
	id, err := strconv.Atoi(c.Param("id"))
	if err == nil {
		err = c.ShouldBindJSON(&in)
	}
	if err == nil {
		err = reseller.Update(id, in)
	}
	reply(c, nil, err)
}

func resellerNewToken(c *gin.Context) {
	row := sessionReseller(c)
	if row == nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	token, err := reseller.NewToken(row.Id)
	reply(c, token, err)
}

func resellerRevokeToken(c *gin.Context) {
	row := sessionReseller(c)
	if row == nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	reply(c, nil, reseller.RevokeToken(row.Id))
}

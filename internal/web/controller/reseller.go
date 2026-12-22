package controller

import (
	_ "embed"
	"net/http"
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

//go:embed reseller_pages/login.html
var resellerPage string

//go:embed reseller_pages/admin.html
var resellerAdminPage string

// NewResellerController mounts the reseller pages. The admin routes accept a
// panel session only, never an API token.
func NewResellerController(g *gin.RouterGroup) {
	csrf := middleware.CSRFMiddleware()
	limit := func(c *gin.Context) { c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10) }

	r := g.Group("/reseller")
	r.GET("/", func(c *gin.Context) { servePage(c, resellerPage) })
	r.POST("/login", limit, csrf, resellerLogin)
	r.POST("/logout", csrf, resellerLogout)
	r.GET("/me", resellerMe)

	clients := &resellerClients{}
	r.GET("/clients", clients.list)
	r.GET("/clients/links/:id", clients.links)
	r.POST("/clients/add", limit, csrf, clients.add)
	r.POST("/clients/del/:id", csrf, clients.del)
	r.POST("/clients/reset/:id", csrf, clients.resetDevices)

	base := &BaseController{}
	r.GET("/admin", base.checkLogin, func(c *gin.Context) { servePage(c, resellerAdminPage) })
	admin := r.Group("/admin/api", base.checkLogin, csrf)
	admin.GET("/list", resellerList)
	admin.GET("/multipliers", func(c *gin.Context) {
		rows, err := service.ListInboundFactors()
		reply(c, rows, err)
	})
	admin.POST("/multipliers", limit, clients.setMultiplier)
	admin.POST("/add", limit, resellerAdd)
	admin.POST("/devices/reset", limit, resetAnyDevices)
	admin.POST("/update/:id", limit, resellerUpdate)
	admin.POST("/del/:id", clients.deleteReseller)
}

func servePage(c *gin.Context, page string) {
	c.Header("Cache-Control", "no-store")
	body := strings.ReplaceAll(page, "__NONCE__", c.GetString("csp_nonce"))
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(body))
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

type inboundOption struct {
	Id     int    `json:"id"`
	Remark string `json:"remark"`
	Port   int    `json:"port"`
}

func inboundOptions() ([]inboundOption, error) {
	rows := []inboundOption{}
	err := database.GetDB().Model(&model.Inbound{}).Select("id", "remark", "port").Order("id").Scan(&rows).Error
	return rows, err
}

func resellerMe(c *gin.Context) {
	row := currentReseller(c)
	if row == nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	all, err := inboundOptions()
	account := reseller.AccountOf(row)
	allowed := []inboundOption{}
	for _, in := range all {
		if account.CanUse(in.Id) {
			allowed = append(allowed, in)
		}
	}
	reply(c, gin.H{"account": row, "active": account.Active(time.Now()), "inbounds": allowed}, err)
}

func resellerList(c *gin.Context) {
	rows, err := reseller.List()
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

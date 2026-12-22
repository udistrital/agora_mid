// @APIVersion 1.0.0
// @Title beego Test API
// @Description beego has a very cool tools to autogenerate documents for your API
// @Contact astaxie@gmail.com
// @TermsOfServiceUrl http://beego.me/
// @License Apache 2.0
// @LicenseUrl http://www.apache.org/licenses/LICENSE-2.0.html
package routers

import (
	"github.com/udistrital/agora_mid/controllers"

	beego "github.com/beego/beego/v2/server/web"
)

func init() {
	ns := beego.NewNamespace("/v1",
		beego.NSNamespace("/proveedores",
			beego.NSRouter("/natural", &controllers.ProveedorNaturalController{}, "post:Post"),
			beego.NSRouter("/natural/caracterizacion", &controllers.CaracterizacionNaturalController{}, "post:Post"),
			beego.NSRouter("/natural/caracterizacion/proveedor/:proveedorId", &controllers.CaracterizacionNaturalController{}, "put:PutPorProveedor"),
			beego.NSRouter("/natural/caracterizacion/:terceroId", &controllers.CaracterizacionNaturalController{}, "put:Put"),
			beego.NSRouter("/natural/:terceroId", &controllers.ProveedorNaturalController{}, "put:Put"),
			beego.NSRouter("/juridica", &controllers.ProveedorJuridicoController{}, "post:Post"),
			beego.NSRouter("/juridica/caracterizacion", &controllers.CaracterizacionJuridicaController{}, "post:Post"),
			beego.NSRouter("/juridica/caracterizacion/proveedor/:proveedorId", &controllers.CaracterizacionJuridicaController{}, "put:PutPorProveedor"),
			beego.NSRouter("/juridica/caracterizacion/:terceroId", &controllers.CaracterizacionJuridicaController{}, "put:Put"),
			beego.NSRouter("/juridica/:terceroId", &controllers.ProveedorJuridicoController{}, "put:Put"),
			beego.NSRouter("/cuenta-bancaria", &controllers.ProveedorCuentaBancariaController{}, "post:Post"),
			beego.NSRouter("/cuenta-bancaria/:terceroId", &controllers.ProveedorCuentaBancariaController{}, "put:Put"),
			beego.NSRouter("/consulta", &controllers.ConsultaProveedorController{}, "post:Post"),
		),
	)
	beego.AddNamespace(ns)
}

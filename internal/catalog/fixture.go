package catalog

import "nlqsql/internal/model"

// Fixture builds the demo governed catalog: a sales order fact table plus
// product and customer dimensions, with Chinese business aliases and
// field-level role permissions.
func Fixture() *model.Catalog {
	orders := &model.Table{
		Name: "dwd_sales_order_d",
		Aliases: []string{
			"订单", "销售订单", "订单表", "销售",
			"销售额", "毛利", "成本", "订单量",
		},
		TimeCol: "order_date",
		Version: 1,
		Fields: []*model.Field{
			{
				Name: "order_id", Column: "order_id", Kind: model.KindDimension,
				DataType: "bigint", Aliases: []string{"订单号", "订单编号"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "order_date", Column: "order_date", Kind: model.KindDimension,
				DataType: "date", Aliases: []string{"日期", "下单日期", "订单日期"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "region", Column: "region", Kind: model.KindDimension,
				DataType: "varchar", Aliases: []string{"区域", "地区", "大区"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "channel", Column: "channel", Kind: model.KindDimension,
				DataType: "varchar", Aliases: []string{"渠道", "销售渠道"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "product_id", Column: "product_id", Kind: model.KindDimension,
				DataType: "bigint", Aliases: []string{"产品编号", "商品编号"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "gmv", Column: "gmv", Kind: model.KindMeasure,
				DataType: "decimal", Aliases: []string{"销售额", "GMV", "成交金额", "营收"},
				MinGrain: model.GrainDay,
				Roles:    []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "order_count", Column: "order_count", Kind: model.KindMeasure,
				DataType: "bigint", Aliases: []string{"订单量", "订单数", "成交订单数"},
				MinGrain: model.GrainDay,
				Roles:    []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "gross_profit", Column: "gross_profit", Kind: model.KindMeasure,
				DataType: "decimal", Aliases: []string{"毛利", "毛利额", "利润"},
				MinGrain: model.GrainMonth,
				Roles:    []string{"manager", "finance"}, Version: 1,
			},
			{
				Name: "cost_amount", Column: "cost_amount", Kind: model.KindMeasure,
				DataType: "decimal", Aliases: []string{"成本", "成本金额"},
				MinGrain: model.GrainDay,
				Roles:    []string{"finance"}, Version: 1,
			},
			{
				Name: "customer_phone", Column: "customer_phone", Kind: model.KindDimension,
				DataType: "varchar", Aliases: []string{"客户手机号", "手机号", "电话"},
				Roles: []string{"finance"}, Version: 1,
			},
		},
	}

	products := &model.Table{
		Name:    "dim_product",
		Aliases: []string{"产品", "商品", "产品表"},
		TimeCol: "",
		Version: 1,
		Fields: []*model.Field{
			{
				Name: "product_id", Column: "product_id", Kind: model.KindDimension,
				DataType: "bigint", Aliases: []string{"产品编号", "商品编号"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "product_name", Column: "product_name", Kind: model.KindDimension,
				DataType: "varchar", Aliases: []string{"产品名称", "商品名称", "品名"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "category", Column: "category", Kind: model.KindDimension,
				DataType: "varchar", Aliases: []string{"品类", "类目", "产品类别"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
		},
	}

	customers := &model.Table{
		Name:    "dim_customer",
		Aliases: []string{"客户", "顾客", "客户表"},
		TimeCol: "",
		Version: 1,
		Fields: []*model.Field{
			{
				Name: "customer_id", Column: "customer_id", Kind: model.KindDimension,
				DataType: "bigint", Aliases: []string{"客户编号", "顾客编号"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "customer_level", Column: "customer_level", Kind: model.KindDimension,
				DataType: "varchar", Aliases: []string{"客户等级", "会员等级"},
				Roles: []string{"analyst", "manager", "finance"}, Version: 1,
			},
			{
				Name: "customer_phone", Column: "customer_phone", Kind: model.KindDimension,
				DataType: "varchar", Aliases: []string{"客户手机号", "手机号"},
				Roles: []string{"finance"}, Version: 1,
			},
		},
	}

	return &model.Catalog{
		SchemaVersion: "v1",
		Tables:        []*model.Table{orders, products, customers},
		UpdatedAt:     model.NowUTC(),
	}
}

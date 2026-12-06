package memoryexport

func fieldCatalog(resources []ResourceKind) []FieldPurpose {
	fields := []FieldPurpose{
		{Path: "manifest.package_id", Purpose: "唯一标识本次导出并关联下载与导入任务", Sensitivity: "internal"},
		{Path: "manifest.tenant_id", Purpose: "声明包所属租户，导入时执行硬性边界校验", Sensitivity: "internal"},
		{Path: "manifest.purpose", Purpose: "声明唯一允许的恢复用途，防止超用途使用", Sensitivity: "internal"},
		{Path: "manifest.resources", Purpose: "记录本包实际包含的资源类型", Sensitivity: "internal"},
		{Path: "manifest.memory_scopes", Purpose: "记录本包实际裁剪后的记忆范围", Sensitivity: "internal"},
		{Path: "manifest.created_at", Purpose: "提供导出时点，便于审计与冲突判断", Sensitivity: "internal"},
		{Path: "manifest.files[].sha256", Purpose: "校验每个 JSON 快照的完整性", Sensitivity: "integrity"},
		{Path: "manifest.field_catalog", Purpose: "逐项说明本包字段用途，满足最小化与可审计要求", Sensitivity: "metadata"},
	}
	if containsResource(resources, ResourceMemories) {
		fields = append(fields,
			FieldPurpose{Path: "memories[].id", Purpose: "稳定标识，用于同一租户内去重与冲突关联", Sensitivity: "internal"},
			FieldPurpose{Path: "memories[].tenant_id", Purpose: "硬性租户边界，导入时拒绝跨租户数据", Sensitivity: "internal"},
			FieldPurpose{Path: "memories[].owner_id", Purpose: "恢复后继续执行成员私有范围的访问控制", Sensitivity: "internal"},
			FieldPurpose{Path: "memories[].scope", Purpose: "保留私有、团队、租户可见范围，避免越权恢复", Sensitivity: "internal"},
			FieldPurpose{Path: "memories[].kind", Purpose: "恢复记忆类型并支持按类型展示", Sensitivity: "internal"},
			FieldPurpose{Path: "memories[].title", Purpose: "提供可读摘要；导出前按敏感模式脱敏", Sensitivity: "redacted"},
			FieldPurpose{Path: "memories[].content", Purpose: "恢复经授权的最小内容；导出前按敏感模式脱敏", Sensitivity: "redacted"},
			FieldPurpose{Path: "memories[].content_sha256", Purpose: "校验脱敏内容完整性并识别重复导入", Sensitivity: "integrity"},
			FieldPurpose{Path: "memories[].purpose", Purpose: "声明本条数据仅可在该用途下恢复", Sensitivity: "internal"},
			FieldPurpose{Path: "memories[].version", Purpose: "判断新旧版本并保留冲突双方来源", Sensitivity: "internal"},
			FieldPurpose{Path: "memories[].updated_at", Purpose: "展示数据时点并辅助人工审核冲突", Sensitivity: "internal"},
		)
	}
	if containsResource(resources, ResourceValidationRuns) {
		fields = append(fields,
			FieldPurpose{Path: "validation_runs[].id", Purpose: "校验记录稳定标识，用于去重与审核关联", Sensitivity: "internal"},
			FieldPurpose{Path: "validation_runs[].tenant_id", Purpose: "确认校验记录属于同一租户", Sensitivity: "internal"},
			FieldPurpose{Path: "validation_runs[].owner_id", Purpose: "恢复校验记录归属并执行范围控制", Sensitivity: "internal"},
			FieldPurpose{Path: "validation_runs[].scope", Purpose: "保留校验记录的可见范围", Sensitivity: "internal"},
			FieldPurpose{Path: "validation_runs[].check", Purpose: "说明执行了哪项校验", Sensitivity: "internal"},
			FieldPurpose{Path: "validation_runs[].status", Purpose: "保留执行结果状态，供审计与恢复判断", Sensitivity: "internal"},
			FieldPurpose{Path: "validation_runs[].execution_result", Purpose: "保留结构化执行结果；敏感键和值已脱敏", Sensitivity: "redacted"},
			FieldPurpose{Path: "validation_runs[].result_preview", Purpose: "提供不泄露原始敏感值的可读脱敏预览", Sensitivity: "redacted"},
			FieldPurpose{Path: "validation_runs[].result_sha256", Purpose: "校验脱敏预览完整性并识别变更", Sensitivity: "integrity"},
			FieldPurpose{Path: "validation_runs[].purpose", Purpose: "限定校验结果只能用于声明的用途", Sensitivity: "internal"},
			FieldPurpose{Path: "validation_runs[].version", Purpose: "区分历史版本并保留冲突来源", Sensitivity: "internal"},
			FieldPurpose{Path: "validation_runs[].executed_at", Purpose: "记录执行时点供审计排序", Sensitivity: "internal"},
		)
	}
	if containsResource(resources, ResourceTombstones) {
		fields = append(fields,
			FieldPurpose{Path: "tombstones[].memory_id", Purpose: "锁定被删除记忆，阻止旧快照将其恢复", Sensitivity: "internal"},
			FieldPurpose{Path: "tombstones[].tenant_id", Purpose: "把删除约束限制在所属租户", Sensitivity: "internal"},
			FieldPurpose{Path: "tombstones[].version", Purpose: "形成按版本拆分的 JSON 快照并比较删除先后", Sensitivity: "internal"},
			FieldPurpose{Path: "tombstones[].deleted_at", Purpose: "证明删除发生时点并辅助审核", Sensitivity: "internal"},
			FieldPurpose{Path: "tombstones[].reason", Purpose: "说明删除依据，便于安全审计", Sensitivity: "internal"},
			FieldPurpose{Path: "tombstones[].source", Purpose: "保留删除记录来源，冲突时不丢失出处", Sensitivity: "internal"},
		)
	}
	if containsResource(resources, ResourceAuthorizations) {
		fields = append(fields,
			FieldPurpose{Path: "authorizations[].id", Purpose: "标识授权记录并保留版本来源", Sensitivity: "internal"},
			FieldPurpose{Path: "authorizations[].tenant_id", Purpose: "限制授权记录在租户内生效", Sensitivity: "internal"},
			FieldPurpose{Path: "authorizations[].subject_id", Purpose: "恢复授权主体与角色绑定", Sensitivity: "internal"},
			FieldPurpose{Path: "authorizations[].role", Purpose: "恢复角色权限，不携带凭据", Sensitivity: "internal"},
			FieldPurpose{Path: "authorizations[].memory_scopes", Purpose: "恢复主体可访问的记忆范围", Sensitivity: "internal"},
			FieldPurpose{Path: "authorizations[].purposes", Purpose: "限定授权只服务于声明用途", Sensitivity: "internal"},
			FieldPurpose{Path: "authorizations[].version", Purpose: "按版本形成授权 JSON 快照并保留历史", Sensitivity: "internal"},
			FieldPurpose{Path: "authorizations[].granted_at", Purpose: "记录授权生效时点供审核", Sensitivity: "internal"},
			FieldPurpose{Path: "authorizations[].revoked", Purpose: "保留撤销状态，避免恢复失效授权", Sensitivity: "internal"},
		)
	}
	return fields
}

func excludedFieldCatalog() []FieldPurpose {
	return []FieldPurpose{
		{Path: "memories[].sensitive_fields", Purpose: "仅用于本地 mock 验证脱敏；任何导出包均排除原始值", Sensitivity: "never-exported"},
		{Path: "memories[].created_at", Purpose: "恢复流程不需要创建时点，按最小化原则排除", Sensitivity: "not-exported"},
		{Path: "validation_runs[].execution_result[].*", Purpose: "密码、令牌、凭据等敏感键值在导出时替换为 [REDACTED]", Sensitivity: "redacted"},
		{Path: "credentials", Purpose: "认证凭据、会话和密钥不属于迁移用途，永不导出", Sensitivity: "never-exported"},
	}
}

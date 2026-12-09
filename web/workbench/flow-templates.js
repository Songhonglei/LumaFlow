export const flowTemplates = {
  monthly: {
    name: "月结异常检查",
    description: "检查科目余额，交给财务人员复核异常。",
    fields: [
      { key:"period", label:"账期", type:"date", required:true },
      { key:"entity", label:"主体", type:"text", required:true },
      { key:"file", label:"科目余额", type:"attachment", required:true },
    ],
    nodes: [
      { id:"check", name:"检查负余额", type:"script", config:"negative_balances", mapping:{file:"input.file"} },
      { id:"review", name:"财务复核", type:"approval", after:["check"] },
    ],
  },
  monthly_check: {
    name: "月结资料校验",
    description: "提取月结负余额检查结果，可供多个父流程复用。",
    fields: [
      { key:"file", label:"科目余额", type:"attachment", required:true },
    ],
    nodes: [
      { id:"check", name:"检查负余额", type:"script", config:"negative_balances", mapping:{file:"input.file"} },
    ],
  },
  materials: {
    name: "材料审核",
    description: "根据材料状态分流，再由指定人员复核。",
    fields: [
      { key:"summary", label:"申请说明", type:"text", required:true },
      { key:"kind", label:"材料类型", type:"enum", required:true, options:["补件","已补齐"] },
      { key:"proof", label:"证明材料", type:"attachment" },
    ],
    nodes: [
      { id:"route", name:"判断是否补件", type:"condition", field:"input.kind", equals:"补件" },
      { id:"missing", name:"汇总待补材料", type:"script", config:"summary", after:["route"], route:"true", mapping:{summary:"input.summary"} },
      { id:"ready", name:"汇总已提交材料", type:"script", config:"summary", after:["route"], route:"false", mapping:{summary:"input.summary"} },
      { id:"review", name:"材料复核", type:"approval", after:["missing","ready"] },
    ],
  },
};

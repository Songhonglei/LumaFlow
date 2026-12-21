import { button, e, field, opt, path, request, time, verifyPasswordConfirmation, passwordVisibility } from "./components.js";
import { localFilterBar, matchesFilter, filterEmpty, mobileDetails } from "./lists.js";

export const spaceRoles = {
  owner:"空间负责人", space_admin:"空间管理员", maintainer:"成员", member:"成员", viewer:"只读成员",
};
const spaceStates = {active:"使用中", frozen:"已冻结", archived:"已归档"};
export const auditActions = {
  "user.create":"创建账号", "user.profile":"更新资料", "user.directory":"更新工作联系方式", "user.password":"更新密码", "user.role":"调整平台角色",
  "user.status":"调整账号状态", "space.create":"创建空间", "space.member":"调整成员", "space.owner":"移交空间",
  "space.settings":"修改空间设置", "space.join":"加入空间", "space.freeze":"冻结空间", "space.unfreeze":"恢复使用", "space.archive":"归档空间", "space.restore":"恢复空间",
  "monitor.acknowledge":"确认告警", "monitor.snooze":"静默告警", "monitor.resolve":"结案告警",
  "monitor.rule.save":"保存告警规则", "monitor.rule.enable":"启用告警规则", "monitor.rule.disable":"停用告警规则", "monitor.rule.delete":"删除告警规则",
  "notification.channel.test":"试发通知渠道", "notification.channel.save":"保存通知渠道", "notification.channel.enable":"启用通知渠道", "notification.channel.disable":"停用通知渠道", "notification.channel.delete":"删除通知渠道",
  "notification.subscription.create":"新建通知设置", "notification.subscription.update":"编辑通知设置", "notification.subscription.pause":"暂停通知设置", "notification.subscription.resume":"启用通知设置", "notification.subscription.delete":"删除通知设置",
  "approval.proxy.set":"设置审批代理", "approval.proxy.revoke":"撤销审批代理", "task.remind":"发送催办", "task.approval.auto":"自动通过", "task.approval.approve":"批准", "task.approval.return":"退回",
  "flow.owner":"移交流程", "flow.admins":"调整流程管理员", "task.assignment":"转派审批", "task.resubmit":"补交材料", "task.retry":"重试任务", "task.cancel":"取消任务",
};
const textButton = (label, action, id) => button(label,action,{kind:"text",id:String(id)});

export function userAvatar(user) {
  const initials = [...(user.displayName || user.name || "")][0] || "";
  const avatar = user.avatar && /^data:image\/(png|jpeg);base64,/.test(user.avatar) ? user.avatar : "";
  return `<span class="avatar" aria-hidden="true">${avatar ? `<img src="${e(avatar)}" alt="">` : e(initials.toUpperCase())}</span>`;
}

const identity = user => `<div class="user-identity">${userAvatar(user)}<span><strong>${e(user.displayName || user.name)}</strong>
  ${user.displayName !== user.name ? `<small class="muted">${e(user.name)}</small>` : ""}</span></div>`;

function table(label, columns, rows, secondary = [], emptyLabel = "暂无记录", compact = false) {
  return `<section class="panel member-list" role="region" aria-label="${label}" tabindex="0">
    <table class="governance-table${compact ? " governance-cards" : ""}" role="table"><thead><tr>${columns.map(text => `<th scope="col" ${secondary.includes(text) ? "data-secondary" : ""}>${e(text)}</th>`).join("")}</tr></thead>
      <tbody>${rows || `<tr><td colspan="${columns.length}" class="muted">${e(emptyLabel)}</td></tr>`}</tbody>
    </table></section>`;
}

const memberStatus = [["active","使用中"],["disabled","已停用"]];
const platformRoles = {super:"超级管理员",admin:"平台管理员",member:"普通成员"};
const platformRole = user => user.superAdmin ? "super" : user.admin ? "admin" : "member";
const accountStatus = user => user.disabled ? "disabled" : "active";
const accountLabel = user => user.disabled ? "已停用" : "使用中";
const accountMatch = (user, role, filters) => matchesFilter(filters,[user.name,user.displayName,user.email],{role,status:accountStatus(user)});

function membersTable(label, users, roleName, operations, filters) {
  const rows = users.map(user => {
    const email = user.email || "—";
    const role = roleName(user);
    return `<tr><th scope="row">${identity(user)}${mobileDetails([["邮箱",email],["角色",role]])}</th>
      <td data-secondary>${e(email)}</td><td data-secondary>${e(role)}</td>
      <td class="governance-status">${accountLabel(user)}</td>${operations ? `<td class="governance-actions"><div class="row">${operations(user)}</div></td>` : ""}</tr>`;
  }).join("");
  return table(label,["名称","邮箱","角色","状态",...(operations ? ["操作"] : [])],rows,["邮箱","角色"],filterEmpty(filters,"暂无成员"),true);
}

export function membersView(members, space, heading, platformAdmin, filters) {
  const manages = space.manage && space.state === "active";
  const canChange = member => member.role !== "owner" &&
    (platformAdmin || space.role === "owner" || member.role !== "space_admin");
  const roles = Object.entries(spaceRoles).filter(([id]) => id !== "maintainer");
  const items = members.filter(user => accountMatch(user,user.role === "maintainer" ? "member" : user.role,filters));
  const operations = manages ? user => canChange(user) ? textButton("调整角色","edit-member",user.id) +
    textButton("移除","remove-member",user.id) : "" : null;
  return heading("成员","",manages ? button("添加","add-member",{kind:"primary",glyph:"plus"}) : "") +
    `<section class="panel">${localFilterBar("members",filters,"搜索账号、名称或邮箱",[
      ["role","角色",roles,"全部角色"],["status","状态",memberStatus,"全部状态"],
    ])}${membersTable("空间成员",items,user => spaceRoles[user.role],operations,filters)}</section>`;
}

export function platformUsersView(users, current, heading, filters) {
  const items = users.filter(user => accountMatch(user,platformRole(user),filters));
  const operations = user => user.superAdmin ? "" : (user.id !== current.id ? textButton("编辑资料","platform-user-profile",user.id) : "") +
    (current.superAdmin || user.id === current.id || !(user.admin || user.pinned)
      ? textButton("工作联系方式","platform-user-directory",user.id) : "") +
    (current.superAdmin && user.id !== current.id && !user.pinned ? textButton("调整角色","platform-user-role",user.id) : "") +
    (user.id !== current.id && !user.pinned ? textButton(user.disabled ? "启用" : "停用","platform-user-status",user.id) : "") +
    (user.id !== current.id && user.hasPassword ? textButton("重置密码","platform-user-password",user.id) : "");
  return heading("平台成员","",button("新建账号","platform-user-create",{kind:"primary",glyph:"plus"})) +
    `<section class="panel">${localFilterBar("platform-users",filters,"搜索账号、名称或邮箱",[
      ["role","角色",Object.entries(platformRoles),"全部角色"],["status","状态",memberStatus,"全部状态"],
    ])}${membersTable("平台成员",items,user => platformRoles[platformRole(user)],operations,filters)}</section>`;
}

export function platformSpacesView(spaces, heading, filters) {
  const rows = spaces.filter(space => matchesFilter(filters,[space.name,space.owner],{status:space.state})).map(space => {
    const owner = space.owner || "待分配";
    return `<tr><th scope="row">${e(space.name)}${mobileDetails([["空间负责人",owner]])}</th><td data-secondary>${e(owner)}</td>
      <td class="governance-status">${e(spaceStates[space.state])}</td><td class="governance-actions"><div class="row">${space.state === "archived"
        ? textButton("恢复","platform-space-restore",space.id)
        : textButton("进入空间","enter-space",space.id) + textButton(space.state === "frozen" ? "解除冻结" : "冻结",space.state === "frozen" ? "platform-space-unfreeze" : "platform-space-freeze",space.id)
        + textButton("归档","platform-space-archive",space.id)
        + (space.state === "active" && !space.ownerId ? textButton("指定负责人","platform-space-owner",space.id) : "")}</div></td></tr>`;
  }).join("");
  return heading("空间","",button("新建空间","new-space",{kind:"primary",glyph:"plus"})) +
    `<section class="panel">${localFilterBar("platform-spaces",filters,"搜索名称或负责人",[
      ["status","状态",Object.entries(spaceStates),"全部状态"],
    ])}${table("平台空间",["名称","空间负责人","状态","操作"],rows,["空间负责人"],filterEmpty(filters,"暂无空间"),true)}</section>`;
}

export function profileView(user, heading) {
  return heading("账户设置") + `<section class="panel account-settings">
    ${identity(user)}
    <dl><dt>邮箱</dt><dd>${e(user.email || "未填写")}</dd>
      <dt>平台角色</dt><dd>${user.superAdmin ? "超级管理员" : user.platformAdmin ? "平台管理员" : "普通成员"}</dd>
      <dt>登录方式</dt><dd>${user.hasPassword ? "账号密码" : "外部登录"}</dd></dl>
    <div class="row">${button("编辑资料","profile-edit",{kind:"primary"})}
      ${user.hasPassword ? button("修改密码","profile-password") : ""}
      ${user.superAdmin ? button("工作联系方式","profile-directory") : ""}${button("Agent 授权","agent-tokens")}</div>
  </section>`;
}

export function auditTable(events, spaces = null) {
  const rows = events.map(event => {
    const actor = event.actor?.name || event.actor?.account || event.actorId;
    const space = spaces ? spaces.get(event.projectId) || event.projectId || "平台" : "";
    const description = event.action==="approval.proxy.set" && event.detail
      ? event.detail.replace(/\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z/g, stamp => time(stamp))
      : event.detail || "—";
    const scope = event.action.startsWith("monitor.rule.") && !event.target ? (event.projectId ? " · 本空间" : " · 全部空间") : "";
    const target = (event.targetName || event.target || "—") + scope;
    const note = `<details><summary>${description.length > 45 ? "查看详情" : e(description === "—" ? "详情" : description)}</summary>
      <dl class="review-details"><dt>事件码</dt><dd><code>${e(event.action)}</code></dd><dt>对象编号</dt><dd>${e(event.target || "—")}</dd>
      ${description.length > 45 ? `<dt>说明</dt><dd>${e(description)}</dd>` : ""}</dl></details>`;
    return `<tr><th scope="row"><time datetime="${e(event.createdAt)}">${e(time(event.createdAt))}</time>
      ${mobileDetails([...(spaces ? [["空间",space]] : []),["对象",target],["事件码",event.action],["对象编号",event.target || "—"],["说明",description]])}</th>
      <td>${e(auditActions[event.action] || event.action)}</td>
      <td>${e(actor)}${event.actor?.name && event.actor.account && event.actor.account !== actor ? `<small class="muted">${e(event.actor.account)}</small>` : ""}</td>
      ${spaces ? `<td data-secondary>${e(space)}</td>` : ""}
      <td data-secondary>${e(target)}</td><td data-secondary>${note}</td></tr>`;
  }).join("");
  return table("治理审计",["时间","操作","操作者",...(spaces ? ["空间"] : []),"对象","说明"],rows,["空间","对象","说明"]);
}

const canManageSpaceAdmins = (space, platformAdmin) =>
  space.state === "active" && (space.role === "owner" || platformAdmin);
const adminCandidates = members => members.filter(user => !user.disabled && !["owner","space_admin"].includes(user.role));
const memberName = user => user.displayName && user.displayName !== user.name
  ? `${user.displayName}（${user.name}）` : user.name;

export function spaceSettingsView(space, members, heading, platformAdmin) {
  const active = space.state === "active";
  const owner = members.find(user => user.role === "owner");
  const admins = members.filter(user => user.role === "space_admin");
  const canManageAdmins = canManageSpaceAdmins(space,platformAdmin);
  const group = (title, action, rows) => `<section class="panel">
    <div class="panel-head"><h2>${title}</h2>${action ? `<div class="row">${action}</div>` : ""}</div>
    <dl class="space-setting-values">${rows}</dl></section>`;
  const adminList = admins.length ? `<ul class="space-admins">${admins.map(user => `<li>
    <span>${e(memberName(user))}${user.disabled ? ' <span class="muted">已停用</span>' : ""}</span>
    ${canManageAdmins && !user.disabled ? textButton("调整角色","edit-member",user.id) : ""}</li>`).join("")}</ul>`
    : '<span class="muted">暂无空间管理员</span>';
  return heading("空间设置") + '<div class="space-settings">' +
    group("基本信息",active ? button("编辑","edit-space-settings") : "",
      `<dt>名称</dt><dd>${e(space.name)}</dd><dt>加入方式</dt><dd>${space.joinOpen ? "开放加入" : "由管理员添加"}</dd>`) +
    group("管理权限",canManageAdmins && adminCandidates(members).length ? button("添加管理员","add-space-admin") : "",
      `<dt>负责人</dt><dd class="row"><span>${e(owner ? memberName(owner) : "待分配")}</span>
      ${active && space.role === "owner" ? button("移交空间","own-space-owner",{kind:"text"}) : ""}</dd>
      <dt>管理员</dt><dd>${adminList}</dd>`) +
    group("空间状态",button(active ? "冻结" : "解除冻结",active ? "own-space-freeze" : "own-space-unfreeze") +
      button("归档","own-space-archive",{kind:"ghost"}),
      `<dt>当前状态</dt><dd><span class="status space-state" data-state="${e(space.state)}">${e(spaceStates[space.state])}</span></dd>`) + "</div>";
}

export function spaceHandoverView(space, approvals, heading, filters) {
  const active = space.state === "active";
  const assignees = [...new Map(approvals.filter(item => item.assigneeId).map(item => [String(item.assigneeId),item.assignee || String(item.assigneeId)]))];
  const rows = approvals.map((item,i) => matchesFilter(filters,[item.name,item.nodeName,item.originator,item.assignee],{assignee:item.assigneeId}) ? `
    <tr><th scope="row">${e(item.name)}${mobileDetails([["节点",item.nodeName],["发起人",item.originator || "—"]])}</th><td data-secondary>${e(item.nodeName)}</td>
    <td data-secondary>${e(item.originator || "—")}</td><td class="governance-assignee">${e(item.assignee || "—")}</td>
    <td class="governance-actions"><div class="row">${textButton("查看任务","view-run",item.id)}
      ${active ? textButton("转派","reassign-approval",i) : ""}</div></td></tr>` : "").join("");
  return heading("待办交接") + `<section class="panel">
      ${localFilterBar("space-handover",filters,"搜索待交接任务",[["assignee","审批人",assignees,"全部审批人"]])}
      ${table("待交接审批",["流程","节点","发起人","审批人","操作"],rows,["节点","发起人"],filterEmpty(filters,"暂无待交接审批"),true)}</section>`;
}

export function governanceActions({state,dialog,render,notice,refreshSpaces,login,saveDraft}) {
  const base = () => "/spaces/" + path(state.space.id);
  const lookup = (items,id) => items.find(item => String(item.id) === id);
  const get = form => Object.fromEntries(new FormData(form));
  const passwordField = (id,label) => field(id,label,{type:"password",required:true,
    extra:`autocomplete="${id === "currentPassword" ? "current-password" : "new-password"}" ${id === "currentPassword" ? "" : 'minlength="10"'} maxlength="72"`,
    trailingAction:passwordVisibility(id)});
  const actionOpts = {blockDismissWhileSubmitting:true};
  const platform = async () => { state.platformUsers = await request("/platform/users"); render(); };
  const members = async () => { state.members = await request(base() + "/members"); render(); };
  const userAction = (user,suffix,body) => request("/platform/users/" + path(user.id) + "/" + suffix,"POST",body);
  const selectMember = (items,label) => field("userId",label,{required:true,options:opt("","请选择") +
    items.map(user => opt(user.id,memberName(user))).join("")});
  const roleFields = (space, selected = "member") => field("role","空间角色",{required:true,options:Object.entries(spaceRoles)
    .filter(([id]) => id !== "owner" && (id !== "maintainer" || selected === id) &&
      (id !== "viewer" || selected === id) && (id !== "space_admin" || state.user.platformAdmin || space.role === "owner"))
    .map(([id,label]) => opt(id,label,selected)).join("")});

  function editMember(user) {
    const formFields = field("login","成员账号",{required:true,value:user?.name,extra:user ? "readonly" : 'autocomplete="off" list="member-candidate-list"'});
    const item = dialog(user ? "调整成员角色" : "添加成员",formFields + (user ? "" : '<datalist id="member-candidate-list"></datalist>') + roleFields(state.space,user?.role),"保存",async form => {
      await request(base() + "/member","PUT",get(form));
      await members();
      notice("成员已保存");
    },actionOpts);
    if (user) return;
    const input = item.querySelector("#login");
    const choices = item.querySelector("datalist");
    const endpoint = base() + "/member-candidates?q=";
    let timer;
    input.addEventListener("input",() => {
      clearTimeout(timer);
      const query = input.value.trim();
      choices.replaceChildren();
      if ([...query].length < 2) return;
      timer = setTimeout(async () => {
        try {
          const matches = await request(endpoint + path(query));
          if (!item.open || input.value.trim() !== query) return;
          for (const person of matches) choices.append(new Option(person.name || person.account,person.account));
        } catch { /* The account field still accepts an exact name. */ }
      },250);
    });
    item.addEventListener("close",() => clearTimeout(timer),{once:true});
  }

  function spaceAction(space, action, source) {
    const labels = {freeze:"冻结",unfreeze:"解除冻结",archive:"归档",restore:"恢复"};
    const descriptions = {freeze:"冻结期间暂停配置和新任务，待审批任务保留。",
      archive:"归档后从空间切换入口移除，历史任务和版本保留。"};
    dialog(labels[action] + "空间",`<p>${e(space.name)}。 ${e(descriptions[action] || "恢复后可继续处理任务。")}</p>`,
      labels[action],async () => {
        await request("/spaces/" + path(space.id) + "/state/" + action,"POST",{});
        await refreshSpaces(source);
        notice("空间状态已更新");
      },actionOpts);
  }

  function spaceOwner(space, source) {
    const content = source === "platform"
      ? field("login","账号",{required:true,extra:'autocomplete="off"'})
      : field("login","新负责人",{required:true,options:opt("","请选择") + state.members.filter(user =>
          !user.disabled && !["owner","viewer"].includes(user.role)).map(user => opt(user.name,user.displayName)).join("")});
    dialog(source === "platform" ? "指定空间负责人" : "移交空间",content,"保存",async form => {
      await request("/spaces/" + path(space.id) + "/owner","POST",get(form));
      await refreshSpaces(source);
      notice("空间负责人已更新");
    },actionOpts);
  }

  function editDirectory(user, refresh) {
    dialog("工作联系方式",
      field("workEmail","工作邮箱",{type:"email",value:user.workEmail,help:"用于在飞书和企业微信通讯录查找成员。",extra:'maxlength="254"'}) +
      field("workMobile","工作手机号",{type:"tel",value:user.workMobile,help:"用于在钉钉通讯录查找成员。",extra:'maxlength="24"'}),
      "保存",async form => {
        await userAction(user,"directory",get(form));
        await refresh();
        notice("工作联系方式已保存");
      },actionOpts);
  }

  function editProfile(user, save) {
    const item = dialog("编辑资料",
      `<div class="avatar-preview" aria-label="头像预览">${userAvatar(user)}</div>` +
      field("displayName","名称",{required:true,value:user.displayName,extra:'maxlength="100" autocomplete="name"'})
      + field("email","邮箱",{type:"email",value:user.email,extra:'maxlength="254" autocomplete="email"'})
      + field("avatar","头像",{type:"file",help:"支持 PNG、JPEG，最大 128 KiB，长宽各不超过 512 像素。",extra:'accept="image/png,image/jpeg"'})
      + (user.avatar ? '<label class="check"><input type="checkbox" name="removeAvatar">移除当前头像</label>' : ""),
      "保存",async form => {
        const values = get(form);
        const file = form.elements.avatar.files[0];
        if (file?.size > 128*1024) throw new Error("头像不能超过 128 KiB");
        const avatar = file ? await new Promise((resolve,reject) => {
          const reader = new FileReader();
          reader.onload = () => resolve(reader.result);
          reader.onerror = () => reject(new Error("无法读取头像文件"));
          reader.readAsDataURL(file);
        }) : values.removeAvatar ? "" : user.avatar || "";
        await save({displayName:values.displayName,email:values.email,avatar});
        notice("资料已保存");
      },actionOpts);
    const filePicker = item.querySelector("#avatar");
    const preview = item.querySelector(".avatar-preview");
    const remove = item.querySelector("[name=removeAvatar]");
    let imageURL;
    const update = () => {
      if (imageURL) URL.revokeObjectURL(imageURL);
      const file = filePicker.files[0];
      imageURL = file && ["image/png","image/jpeg"].includes(file.type) ? URL.createObjectURL(file) : null;
      preview.innerHTML = imageURL ? `<span class="avatar"><img src="${e(imageURL)}" alt="新头像"></span>` :
        userAvatar(remove?.checked ? {...user,avatar:""} : user);
    };
    filePicker.addEventListener("change",() => { if (remove) remove.checked = false; update(); });
    remove?.addEventListener("change",() => { if (remove.checked) filePicker.value = ""; update(); });
    item.addEventListener("close",() => { if (imageURL) URL.revokeObjectURL(imageURL); },{once:true});
    item.querySelector("#displayName").focus();
  }

  const actions = {
    "add-member": () => editMember(),
    "add-space-admin": () => {
      const eligible = adminCandidates(state.members);
      if (!canManageSpaceAdmins(state.space,state.user.platformAdmin) || !eligible.length) return;
      dialog("添加空间管理员",field("login","成员",{required:true,options:opt("","请选择") +
        eligible.map(user => opt(user.name,memberName(user))).join("")}),"添加",async form => {
        await request(base() + "/member","PUT",{login:get(form).login,role:"space_admin"});
        await members();
        notice("已添加空间管理员");
      },actionOpts);
    },
    "edit-space-settings": () => {
      const space = state.space;
      dialog("编辑空间",field("name","名称",{value:space.name,required:true,extra:'maxlength="100"'}) +
        `<label class="check"><input type="checkbox" name="joinOpen" ${space.joinOpen ? "checked" : ""}>允许平台成员自行加入</label>`,
        "保存",async form => {
          const data = get(form);
          await request("/spaces/" + path(space.id) + "/settings","PUT",{name:data.name,joinOpen:Boolean(data.joinOpen)});
          await refreshSpaces("space");
          notice("空间已保存");
        },actionOpts);
    },
    "platform-user-directory": id => {
      const user = lookup(state.platformUsers,id);
      if (user && !user.superAdmin) editDirectory(user,platform);
    },
    "profile-directory": () => {
      if (state.user.superAdmin) editDirectory(state.user,async () => {
        state.user = await request("/profile");
        render();
      });
    },
    "platform-user-profile": id => {
      const user = lookup(state.platformUsers,id);
      editProfile(user,async values => {
        await userAction(user,"profile",values);
        await platform();
      });
    },
    "edit-member": id => editMember(lookup(state.members,id)),
    "remove-member": async id => {
      const user = lookup(state.members,id);
      const impact = await request(base() + "/members/" + path(id) + "/dependencies");
      dialog("移除成员",`<p>移除 ${e(user.displayName)} 后，其空间权限立即失效。</p>` + impactSummary(impact),"移除",async () => {
        await request(base() + "/members/" + path(id),"DELETE",{});
        await members();
        notice("已移除成员");
      },actionOpts);
    },
    "profile-edit": () => editProfile(state.user,async values => {
      state.user = await request("/profile","PUT",values);
      render();
    }),
    "profile-password": () => dialog("修改密码",passwordField("currentPassword","当前密码") +
      passwordField("newPassword","新密码") + passwordField("confirmPassword","确认新密码") +
      '<p class="muted">保存后需要重新登录。</p>',"保存",async form => {
        verifyPasswordConfirmation(form,"newPassword","confirmPassword");
        await request("/profile/password","POST",get(form));
        await login();
        notice("密码已更新，请重新登录");
      },actionOpts),
    "platform-user-create": () => dialog("新建账号",field("login","账号",{required:true,extra:'autocomplete="off"'}) +
      passwordField("password","初始密码") + passwordField("confirmPassword","确认初始密码"),"创建",async form => {
        verifyPasswordConfirmation(form,"password","confirmPassword");
        await request("/platform/users","POST",get(form));
        await platform();
        notice("账号已创建");
      },actionOpts),
    "platform-user-role": id => {
      const user = lookup(state.platformUsers,id);
      dialog("调整平台角色",field("role","平台角色",{options:opt("user","普通用户",user.admin ? "admin" : "user")
        + opt("admin","平台管理员",user.admin ? "admin" : "user")}),"保存",async form => {
          await userAction(user,"role",get(form));
          await platform();
          notice("平台角色已更新");
        },actionOpts);
    },
    "platform-user-status": async id => {
      const user = lookup(state.platformUsers,id), disabled = !user.disabled, label = disabled ? "停用" : "启用";
      const impact = disabled ? await request("/platform/users/" + path(user.id) + "/dependencies") : null;
      dialog(label + "账号",`<p>${e(user.displayName)}。 ${disabled ? "停用后现有会话和 API 密钥立即失效。" : "启用后可以重新登录。"}</p>`
        + (impact ? impactSummary(impact) : ""),label,async () => {
        await userAction(user,"status",{disabled});
        await platform();
        notice("账号状态已更新");
      },actionOpts);
    },
    "platform-user-password": id => {
      const user = lookup(state.platformUsers,id);
      dialog("重置密码",`<p>${e(user.displayName)} 需要使用新密码重新登录。</p>` + passwordField("newPassword","新密码") +
        passwordField("confirmPassword","确认新密码"),"重置",async form => {
        verifyPasswordConfirmation(form,"newPassword","confirmPassword");
        await userAction(user,"password",get(form));
        notice("密码已重置");
      },actionOpts);
    },
    "platform-space-owner": id => spaceOwner(lookup(state.platformSpaces,id),"platform"),
    "own-space-owner": () => spaceOwner(state.space,"space"),
    "reassign-approval": id => {
      const item = state.approvals[Number(id)];
      const eligible = state.members.filter(user => !user.disabled && user.role !== "viewer" &&
        user.id !== item.assigneeId && user.id !== item.originatorId);
      dialog("转派审批",selectMember(eligible,"新审批人") + field("reason","转派原因",{required:true,extra:'maxlength="100"'}),
        "转派",async form => {
          const data = get(form);
          await request("/runs/" + path(item.id) + "/assignment","POST",{...item,userId:Number(data.userId),reason:data.reason});
          state.approvals = await request(base() + "/approvals");
          render();
          notice("已转派审批");
        },actionOpts);
    },
    "edit-flow-admins": async () => {
      const flow = state.draft;
      const endpoint = "/flows/" + path(flow.id) + "/admins";
      const current = await request(endpoint);
      if (state.draft !== flow || state.view !== "editor") return;
      const selected = current.adminIds || [];
      const choices = current.candidates.filter(user => user.id !== current.ownerId);
      const fields = choices.map(user => `<label class="check"><input type="checkbox" name="admin" value="${user.id}"
        ${selected.includes(user.id) ? "checked" : ""}>${e(user.name)}</label>`).join("");
      dialog("流程管理员",`<p>可编辑、试跑和发布此流程，并管理流程下的事项。</p>
        <fieldset><legend>空间成员</legend><div class="scope-spaces">${fields || "暂无可添加成员"}</div></fieldset>`,
        "保存",async form => {
          const adminIds = new FormData(form).getAll("admin").map(Number);
          await request(endpoint,"PUT",{adminIds,expectedAdminIds:selected});
          state.draft.adminIds = adminIds;
          render();
          notice("流程管理员已保存");
        },actionOpts);
    },
    "edit-flow-owner": async () => {
      const project = state.space.id;
      const flow = state.draft;
      const roster = await request(base() + "/members");
      if (state.space?.id !== project || state.draft !== flow || state.view !== "editor") return;
      const eligible = roster.filter(user => !user.disabled && user.role !== "viewer");
      dialog("流程负责人",selectMember(eligible,"负责人"),"保存",async form => {
        const id = Number(get(form).userId);
        const saved = await saveDraft();
        await request("/flows/" + path(saved.id) + "/owner","POST",{userId:id});
        state.draft.ownerId = id;
        state.draft.ownerName = eligible.find(user => user.id === id)?.displayName;
        render();
        notice("流程负责人已更新");
      },actionOpts);
    },
  };
  for (const action of ["freeze","unfreeze","archive","restore"]) {
    actions["platform-space-" + action] = id => spaceAction(lookup(state.platformSpaces,id),action,"platform");
    actions["own-space-" + action] = () => spaceAction(state.space,action,"space");
  }
  return actions;
}

function impactSummary(impact) {
  const rows = Object.entries({spaces:"负责人空间",flows:"负责流程",approvals:"待审批",triggers:"触发器"})
    .filter(([key]) => impact[key]?.length)
    .map(([key,label]) => `<li><strong>${label}</strong> · ${e(impact[key].join("、"))}</li>`);
  return rows.length ? `<ul>${rows.join("")}</ul>` : "";
}

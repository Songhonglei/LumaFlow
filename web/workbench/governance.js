import { button, e, field, opt, path, request, time } from "./components.js";

export const spaceRoles = {
  owner:"空间负责人", space_admin:"空间管理员", maintainer:"成员", member:"成员", viewer:"只读成员",
};
const spaceStates = {active:"使用中", frozen:"已冻结", archived:"已归档"};
const auditActions = {
  "user.create":"创建账号", "user.profile":"更新资料", "user.password":"更新密码", "user.role":"调整平台角色",
  "user.status":"调整账号状态", "space.create":"创建空间", "space.member":"调整成员", "space.owner":"移交空间",
  "space.settings":"修改空间设置", "space.join":"加入空间", "space.freeze":"冻结空间", "space.unfreeze":"恢复使用", "space.archive":"归档空间", "space.restore":"恢复空间",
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

function table(label, columns, rows) {
  return `<section class="panel member-list" role="region" aria-label="${label}" tabindex="0">
    <table class="governance-table"><thead><tr>${columns.map(text => `<th scope="col">${e(text)}</th>`).join("")}</tr></thead>
      <tbody>${rows || `<tr><td colspan="${columns.length}" class="muted">暂无记录</td></tr>`}</tbody>
    </table></section>`;
}

export function membersView(members, space, heading, platformAdmin) {
  const manages = space.manage && space.state === "active";
  const canChange = member => manages && member.role !== "owner" &&
    (platformAdmin || space.role === "owner" || member.role !== "space_admin");
  const rows = members.map(user => `<tr><th scope="row">${identity(user)}</th><td>${e(user.email || "—")}</td>
    <td>${e(spaceRoles[user.role])}</td><td>${user.disabled ? "已停用" : "使用中"}</td>
    ${manages ? `<td><div class="row">${canChange(user) ? textButton("调整角色","edit-member",user.id) +
        textButton("移除","remove-member",user.id) : ""}</div></td>` : ""}</tr>`).join("");
  return heading("成员","",manages ? button("添加","add-member",{kind:"primary",glyph:"plus"}) : "") +
    table("空间成员",["名称","邮箱","角色","状态",...(manages ? ["操作"] : [])],rows);
}

export function platformUsersView(users, current, heading) {
  const rows = users.map(user => `<tr><th scope="row">${identity(user)}</th><td>${e(user.email || "—")}</td>
    <td>${user.superAdmin ? "超级管理员" : user.admin ? "平台管理员" : "普通成员"}</td><td>${user.disabled ? "已停用" : "使用中"}</td>
    <td><div class="row">${!user.superAdmin && user.id !== current.id ? textButton("编辑资料","platform-user-profile",user.id) : ""}
      ${current.superAdmin && user.id !== current.id && !user.pinned ? textButton("调整角色","platform-user-role",user.id) : ""}
      ${user.id !== current.id && !user.pinned ? textButton(user.disabled ? "启用" : "停用","platform-user-status",user.id) : ""}
      ${user.id !== current.id && !user.superAdmin && user.hasPassword ? textButton("重置密码","platform-user-password",user.id) : ""}</div></td></tr>`).join("");
  return heading("平台成员","",button("新建账号","platform-user-create",{kind:"primary",glyph:"plus"})) +
    table("平台成员",["名称","邮箱","平台角色","状态","操作"],rows);
}

export function platformSpacesView(spaces, heading) {
  const rows = spaces.map(space => `<tr><th scope="row">${e(space.name)}</th><td>${e(space.owner || "待分配")}</td>
    <td>${e(spaceStates[space.state])}</td><td><div class="row">${space.state === "archived"
      ? textButton("恢复","platform-space-restore",space.id)
      : textButton("进入空间","enter-space",space.id) + textButton(space.state === "frozen" ? "解除冻结" : "冻结",space.state === "frozen" ? "platform-space-unfreeze" : "platform-space-freeze",space.id)
      + textButton("归档","platform-space-archive",space.id)
      + (space.state === "active" && !space.ownerId ? textButton("指定负责人","platform-space-owner",space.id) : "")}</div></td></tr>`).join("");
  return heading("空间","",button("新建空间","new-space",{kind:"primary",glyph:"plus"})) +
    table("平台空间",["名称","空间负责人","状态","操作"],rows);
}

export function profileView(user, heading) {
  return heading("账户设置") + `<section class="panel account-settings">
    ${identity(user)}
    <dl><dt>邮箱</dt><dd>${e(user.email || "未填写")}</dd>
      <dt>平台角色</dt><dd>${user.superAdmin ? "超级管理员" : user.platformAdmin ? "平台管理员" : "普通成员"}</dd>
      <dt>登录方式</dt><dd>${user.hasPassword ? "账号密码" : "外部登录"}</dd></dl>
    <div class="row">${button("编辑资料","profile-edit",{kind:"primary"})}
      ${user.hasPassword ? button("修改密码","profile-password") : ""}</div>
  </section>`;
}

export function auditView(events, heading, navigate) {
  const last = events.at(-1);
  const rows = events.map(event => `<tr><th scope="row">${e(auditActions[event.action] || event.action)}</th>
    <td>${e(time(event.createdAt))}</td><td>${e(event.actorId)}</td><td>${e(event.target)}</td><td>${e(event.detail || "—")}</td></tr>`).join("");
  return heading("审计","",last && events.length >= 100 ? button("更早记录",navigate,{id:String(last.id)}) : "") +
    table("治理审计",["操作","时间","操作者编号","对象","说明"],rows);
}

export function spaceSettingsView(space, approvals, heading) {
  const active = space.state === "active";
  const rows = approvals.map((item,i) => `<tr><th scope="row">${e(item.name)}</th><td>${e(item.nodeName)}</td>
    <td>${e(item.originator || "—")}</td><td>${e(item.assignee || "—")}</td>
    ${active ? `<td>${textButton("转派","reassign-approval",i)}</td>` : ""}</tr>`).join("");
  return heading("空间设置","",`<div class="row">
    ${active ? button("编辑","edit-space-settings") : ""}
    ${active && space.role === "owner" ? button("移交空间","own-space-owner") : ""}
    ${button(active ? "冻结" : "解除冻结",active ? "own-space-freeze" : "own-space-unfreeze")}
    ${button("归档","own-space-archive")}
    ${button("站外通知","navigate",{id:"outbound"})}
    ${button("审计","navigate",{id:"space-audit"})}</div>`)
    + `<section class="panel account-settings"><h2>${e(space.name)}</h2><p class="muted">${e(spaceStates[space.state])} · ${space.joinOpen ? "开放加入" : "由管理员添加"}</p></section>`
    + `<h2 class="governance-heading">待办交接</h2>`
    + table("待交接审批",["流程","节点","发起人","审批人",...(active ? ["操作"] : [])],rows);
}

export function governanceActions({state,dialog,render,notice,refreshSpaces,login,saveDraft}) {
  const base = () => "/spaces/" + path(state.space.id);
  const lookup = (items,id) => items.find(item => String(item.id) === id);
  const get = form => Object.fromEntries(new FormData(form));
  const passwordField = (id,label) => field(id,label,{type:"password",required:true,
    extra:`autocomplete="${id === "currentPassword" ? "current-password" : "new-password"}" ${id === "currentPassword" ? "" : 'minlength="10"'} maxlength="72"`});
  const actionOpts = {blockDismissWhileSubmitting:true};
  const platform = async () => { state.platformUsers = await request("/platform/users"); render(); };
  const members = async () => { state.members = await request(base() + "/members"); render(); };
  const userAction = (user,suffix,body) => request("/platform/users/" + path(user.id) + "/" + suffix,"POST",body);
  const selectMember = (items,label) => field("userId",label,{required:true,options:opt("","请选择") +
    items.map(user => opt(user.id,user.displayName === user.name ? user.name : user.displayName + "（" + user.name + "）")).join("")});
  const roleFields = (space, selected = "member") => field("role","空间角色",{required:true,options:Object.entries(spaceRoles)
    .filter(([id]) => id !== "owner" && (id !== "maintainer" || selected === id) &&
      (id !== "viewer" || selected === id) && (id !== "space_admin" || state.user.platformAdmin || space.role === "owner"))
    .map(([id,label]) => opt(id,label,selected)).join("")});

  function editMember(user) {
    const formFields = field("login","成员账号",{required:true,value:user?.name,extra:user ? "readonly" : 'autocomplete="off"'});
    dialog(user ? "调整成员角色" : "添加成员",formFields + roleFields(state.space,user?.role),"保存",async form => {
      await request(base() + "/member","PUT",get(form));
      await members();
      notice("成员已保存");
    },actionOpts);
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

  function editProfile(user, save) {
    const item = dialog("编辑资料",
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
    item.querySelector("#displayName").focus();
  }

  const actions = {
    "add-member": () => editMember(),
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
      passwordField("newPassword","新密码") + '<p class="muted">保存后需要重新登录。</p>',"保存",async form => {
        await request("/profile/password","POST",get(form));
        await login();
        notice("密码已更新，请重新登录");
      },actionOpts),
    "platform-user-create": () => dialog("新建账号",field("login","账号",{required:true,extra:'autocomplete="off"'}) +
      passwordField("password","初始密码"),"创建",async form => {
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
      dialog("重置密码",`<p>${e(user.displayName)} 需要使用新密码重新登录。</p>` + passwordField("newPassword","新密码"),"重置",async form => {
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

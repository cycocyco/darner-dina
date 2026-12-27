package ui

import (
	"fmt"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/i18n"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// Graphics page top tabs. The sidebar entry stays "画面"; inside the page a
// Magpie-style tab bar replaces the old waterfall scroll. Expert items live
// at the bottom of their topic tab (collapsed) instead of one giant group,
// and DLSS 5 gets the last tab of its own.
const (
	graphicsTabCommon = iota
	graphicsTabLighting
	graphicsTabWorld
	graphicsTabDisplay
	graphicsTabDLSS5
)

func graphicsTabLabels() []string {
	return []string{
		i18n.T("常用"),
		i18n.T("光照与阴影"),
		i18n.T("世界与流式"),
		i18n.T("显示与效果"),
		"DLSS 5",
	}
}

func (a *App) graphicsPage() {
	a.frameContentPadding(func() {
		a.pageHeader(i18n.T("画面"), i18n.T("修改即写入 settings.ini，与游戏内 F1 菜单保持一致，下次启动生效。"))
		a.pageNotice()
		if a.ws == nil {
			return
		}
		a.settingsAbsentNotice()
		groups := graphicsSettingGroups()
		// Search left, tabs centered, equal spacer right keeps tabs true-center.
		mgo.Row().
			Style(s.Width(s.Fill), s.Margin(10, 0, 0, 0), s.Gap(12), s.Align(s.Center)).
			Children(func() {
				mgo.TextInput(a.graphicsSearch).
					Placeholder(i18n.T("搜索设置项…")).
					Label(i18n.T("搜索画面设置")).
					Style(
						s.Width(200),
						s.Height(30),
						s.Padding(0, 12),
						s.Background(colCard),
						s.BorderWidth(1),
						s.BorderColor(colBorderStrong),
						s.Radius(9),
						s.FontSize(12.5),
						s.TextColor(colText),
					)
				mgo.Row().
					Style(s.Grow(1), s.Justify(s.Center)).
					Children(func() {
						a.settingsTabBar(graphicsTabLabels(), a.graphicsTab, groups)
					})
				mgo.Box().Style(s.Width(200), s.NoShrink(true))
			})
		mgo.Dynamic(func() {
			q := strings.TrimSpace(a.graphicsSearch.Get())
			if q != "" {
				// Search spans every tab.
				a.filteredSettingCards(a.graphicsSearch, groups)
				return
			}
			tab := a.graphicsTab.Get()
			var tabGroups []settingsGroup
			for _, g := range groups {
				if g.Tab == tab {
					tabGroups = append(tabGroups, g)
				}
			}
			a.filteredSettingCards(a.graphicsSearch, tabGroups)
		})
		a.pageFooter(func() {
			reset := smallButton(i18n.T("还原本页默认"), a.onResetGraphics)
			if a.running {
				reset = reset.Disabled(true)
			}
		})
	})
}

// settingsTabBar renders a top tab strip; a tab with session-modified
// settings carries a small count so edits are findable after switching away.
func (a *App) settingsTabBar(labels []string, sig *mgo.Signal[int], groups []settingsGroup) {
	mgo.Dynamic(func() {
		active := sig.Get()
		_ = a.dirtySig.Get()
		mgo.Row().
			Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).
			Children(func() {
				for i, label := range labels {
					i, label := i, label
					modified := 0
					for _, g := range groups {
						if g.Tab != i {
							continue
						}
						for _, st := range g.Items {
							if a.dirty[st.Key] {
								modified++
							}
						}
					}
					text := label
					if modified > 0 {
						text = fmt.Sprintf("%s · %d", label, modified)
					}
					style := s.Of(
						s.Height(30),
						s.Padding(0, 14),
						s.Radius(8),
						s.FontSize(13),
						s.FontWeight(s.Medium),
						s.TextColor(colTextMuted),
						s.Hover(s.Background(colSurfaceHover), s.TextColor(colText)),
					)
					if i == active {
						style = s.Of(style,
							s.Background(colSurface),
							s.BorderWidth(1),
							s.BorderColor(colBorderStrong),
							s.TextColor(colText),
							s.FontWeight(s.Semibold),
						)
					}
					mgo.Button(text).Style(style).OnClick(func() {
						sig.Set(i)
					})
				}
			})
	})
}

// expertLightingKeys are the expert items that belong to the lighting tab;
// every other expert item goes to world/streaming except the display misc
// set below.
var expertLightingKeys = map[string]bool{
	"directional_shadow_quality": true, "global_illumination_quality": true,
	"lighting_quality": true, "local_shadow_quality": true,
	"mirror_quality": true, "reflection_quality": true,
	"subsurface_scatter_quality": true, "volumetrics_quality": true,
	"volumetrics_raymarch_quality": true, "alpha_transmission": true,
	"bvh_quality": true, "directional_screen_space_shadow_quality": true,
	"rt_directional_shadows": true, "rt_local_shadows": true,
	"rt_lod_light_shadows": true, "rt_dynamic_shadows": true,
	"shadow_alpha_shadow_quality": true, "shadow_alpha_tinted_shadows": true,
	"shadow_grass_shadows": true, "shadow_long_shadows": true,
	"shadow_particle_shadows": true, "shadow_soft_shadows": true,
	"ssro_sample_count": true, "volumetrics_lighting_quality": true,
	"volumetrics_raymarch_resolution_unclamped": true,
	"water_lighting_quality":                    true, "water_reflection_res_x": true,
	"water_reflection_res_y": true, "water_reflection_ssr": true,
	"world_height_shadow_quality": true, "timecycle_quality": true,
}

var expertShadowKeys = map[string]bool{
	"directional_shadow_quality": true, "local_shadow_quality": true,
	"directional_screen_space_shadow_quality": true,
	"rt_directional_shadows":                  true, "rt_local_shadows": true,
	"rt_lod_light_shadows": true, "rt_dynamic_shadows": true,
	"shadow_alpha_shadow_quality": true, "shadow_alpha_tinted_shadows": true,
	"shadow_grass_shadows": true, "shadow_long_shadows": true,
	"shadow_particle_shadows": true, "shadow_soft_shadows": true,
	"world_height_shadow_quality": true,
}

var expertVolumetricWaterKeys = map[string]bool{
	"volumetrics_quality": true, "volumetrics_raymarch_quality": true,
	"volumetrics_lighting_quality":              true,
	"volumetrics_raymarch_resolution_unclamped": true,
	"water_lighting_quality":                    true, "water_reflection_res_x": true,
	"water_reflection_res_y": true, "water_reflection_ssr": true,
}

var expertWorldDetailKeys = map[string]bool{
	"particle_quality": true, "tessellation": true,
	"damage_models_enabled": true, "decal_quality": true,
	"deepsurface_quality": true, "grass_lod": true,
	"object_detail_distance": true, "small_cull_threshold": true,
	"pom_quality": true, "tree_quality": true,
	"tree_tessellation_enabled": true, "imposter_quality": true,
}

var expertTextureStreamKeys = map[string]bool{
	"texture_quality": true, "decoration_texture_shift": true,
	"texture_distance_all": true, "texture_distance_high_mat": true,
	"texture_distance_medium_mat": true, "texture_distance_low_mat": true,
	"texture_distance_buildings": true, "texture_distance_objects": true,
	"texture_distance_hd_models": true, "texture_distance_lone_hd": true,
	"texture_distance_distant": true, "texture_distance_far_1": true,
	"texture_distance_far_2": true, "texture_distance_far_3": true,
	"texture_distance_far_4": true, "texture_upgrades_a_frame": true,
	"texture_streaming_quality": true, "people_texture_limit": true,
	"people_props_texture_limit": true, "vehicle_texture_limit": true,
	"weapon_texture_limit": true, "texture_level_bias": true,
}

var expertVehicleCharKeys = map[string]bool{
	"fur_display_quality": true, "hair_gpu_memory_budget": true,
	"hair_simulation_quality": true, "vehicle_lod_bias": true,
	"vehicle_hd_count": true,
}

var expertDisplayKeys = map[string]bool{
	"desired_fps": true, "graphics_quality_preset": true,
	"sharpen_intensity": true, "map_msaa": true,
	"lens_flares_screen_res_div_exponent": true,
}

func graphicsSettingGroups() []settingsGroup {
	seen := map[string]bool{}
	// Resolution and window/fullscreen mode stay adjacent at the top of the
	// display card; the remaining advanced display items go to 显示与效果.
	display := takeSettingsByKeys(seen, "resolution", "display_mode", "frame_rate", "motion_blur")
	upscale := takePageGroup(core.PageGraphics, core.GroupUpscale, seen)
	quality := takePageGroup(core.PageAdvanced, "quality", seen)
	dlss5 := takePageGroup(core.PageGraphics, core.GroupDLSS5, seen)
	expert := takeExpertSettings([]string{core.PageGraphics, core.PageAdvanced}, true, seen)
	var shadow, lightReflect, volumetricWater []core.Setting
	var worldDetail, textureStream, vehicleChar, waterSystem, expertDisplay []core.Setting
	for _, st := range expert {
		switch {
		case expertShadowKeys[st.Key]:
			shadow = append(shadow, st)
		case expertVolumetricWaterKeys[st.Key]:
			volumetricWater = append(volumetricWater, st)
		case expertLightingKeys[st.Key]:
			lightReflect = append(lightReflect, st)
		case expertWorldDetailKeys[st.Key]:
			worldDetail = append(worldDetail, st)
		case expertTextureStreamKeys[st.Key]:
			textureStream = append(textureStream, st)
		case expertVehicleCharKeys[st.Key]:
			vehicleChar = append(vehicleChar, st)
		case expertDisplayKeys[st.Key]:
			expertDisplay = append(expertDisplay, st)
		default:
			waterSystem = append(waterSystem, st)
		}
	}
	groups := []settingsGroup{
		{Title: i18n.T("显示"), Hint: i18n.T("分辨率与窗口模式相邻；帧率上限与动态模糊"),
			Items: display, Tab: graphicsTabCommon, Key: "gfx-display", Foldable: true},
		{Title: i18n.T("超分辨率"), Items: upscale, Tab: graphicsTabCommon, Key: "gfx-upscale", Foldable: true},
		{Title: i18n.T("质量与世界"), Hint: i18n.T("纹理、行人/交通密度、绘制距离与渲染比例"),
			Items: quality, Tab: graphicsTabCommon, Key: "gfx-quality", Foldable: true},
		{Title: i18n.T("阴影"), Hint: expertGroupHint, Items: shadow, Tab: graphicsTabLighting, Key: "gfx-shadow", Foldable: true},
		{Title: i18n.T("光照与反射"), Hint: expertGroupHint, Items: lightReflect, Tab: graphicsTabLighting, Key: "gfx-light-reflect", Foldable: true},
		{Title: i18n.T("体积与水面"), Hint: expertGroupHint, Items: volumetricWater, Tab: graphicsTabLighting, Key: "gfx-volumetric-water", Foldable: true},
		{Title: i18n.T("世界细节"), Hint: expertGroupHint, Items: worldDetail, Tab: graphicsTabWorld, Key: "gfx-world-detail", Foldable: true},
		{Title: i18n.T("纹理与流式"), Hint: expertGroupHint, Items: textureStream, Tab: graphicsTabWorld, Key: "gfx-texture-stream", Foldable: true},
		{Title: i18n.T("载具与角色"), Hint: expertGroupHint, Items: vehicleChar, Tab: graphicsTabWorld, Key: "gfx-vehicle-char", Foldable: true},
		{Title: i18n.T("水面与系统"), Hint: expertGroupHint, Items: waterSystem, Tab: graphicsTabWorld, Key: "gfx-water-system", Foldable: true},
		{Title: i18n.T("专家设置"), Hint: expertGroupHint, Items: expertDisplay, Tab: graphicsTabDisplay, Key: "gfx-expert-display", Foldable: true},
		{Title: i18n.T("DLSS 5 神经渲染"), Hint: i18n.T("需要 nvngx_dlssnr.dll（276,162,560 字节）"),
			Items: dlss5, Tab: graphicsTabDLSS5, Key: "gfx-dlss5", Foldable: true},
	}
	rest := takeRemainingGroups([]string{core.PageGraphics, core.PageAdvanced}, seen,
		[]string{"general", "layer"}, i18n.T("其他"))
	for i := range rest {
		rest[i].Key = "gfx-rest-" + rest[i].Key
		rest[i].Foldable = true
		// Memory/streaming budgets belong with world streaming; everything
		// else (display extras, panel, general, menu) goes to 显示与效果.
		title := rest[i].Title
		if title == i18n.T("内存与预算") || title == i18n.T("管线与缓存") {
			rest[i].Tab = graphicsTabWorld
		} else {
			rest[i].Tab = graphicsTabDisplay
		}
	}
	groups = append(groups, rest...)
	return nonEmptyGroups(groups)
}

// searchTabRow renders search left, tabs centered, equal spacer right so
// tabs stay true-center (the graphics/controls page pattern).
func (a *App) searchTabRow(search *mgo.Signal[string], searchLabel string, labels []string, sig *mgo.Signal[int], groups []settingsGroup) {
	mgo.Row().
		Style(s.Width(s.Fill), s.Margin(10, 0, 0, 0), s.Gap(12), s.Align(s.Center)).
		Children(func() {
			mgo.TextInput(search).
				Placeholder(i18n.T("搜索设置项…")).
				Label(searchLabel).
				Style(
					s.Width(200),
					s.Height(30),
					s.Padding(0, 12),
					s.Background(colCard),
					s.BorderWidth(1),
					s.BorderColor(colBorderStrong),
					s.Radius(9),
					s.FontSize(12.5),
					s.TextColor(colText),
				)
			mgo.Row().
				Style(s.Grow(1), s.Justify(s.Center)).
				Children(func() {
					a.settingsTabBar(labels, sig, groups)
				})
			mgo.Box().Style(s.Width(200), s.NoShrink(true))
		})
}

// tabbedSettingCards renders the active tab's groups, or every tab's groups
// while searching.
func (a *App) tabbedSettingCards(search *mgo.Signal[string], sig *mgo.Signal[int], groups []settingsGroup) {
	mgo.Dynamic(func() {
		q := strings.TrimSpace(search.Get())
		if q != "" {
			a.filteredSettingCards(search, groups)
			return
		}
		tab := sig.Get()
		var tabGroups []settingsGroup
		for _, g := range groups {
			if g.Tab == tab {
				tabGroups = append(tabGroups, g)
			}
		}
		a.filteredSettingCards(search, tabGroups)
	})
}

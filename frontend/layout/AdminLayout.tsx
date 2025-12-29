import { getCurrentLocation } from 'f61ui/browserutils';
import { GlyphiconIcon, Panel } from 'f61ui/component/bootstrap';
import { Breadcrumb } from 'f61ui/component/breadcrumbtrail';
import { NavLink, renderNavLink } from 'f61ui/component/navigation';
import * as r from 'generated/frontend_uiroutes';
import { AppDefaultLayout } from 'layout/appdefaultlayout';
import * as React from 'react';

interface AdminLayoutProps {
	title: string;
	breadcrumbs: Breadcrumb[];
	children: React.ReactNode;
}

export class AdminLayout extends React.Component<AdminLayoutProps, {}> {
	render() {
		const currLoc = getCurrentLocation();

		function mkLink(title: string, icon: GlyphiconIcon, url: string): NavLink {
			return {
				title,
				glyphicon: icon,
				url,
				active: url === currLoc,
			};
		}

		const settingsLinks: NavLink[] = [
			mkLink('Health & server info', 'dashboard', r.serverInfoURL()),
			mkLink('Volumes & mounts', 'hdd', r.volumesURL()),
			mkLink('Subsystems', 'tasks', r.subsystemsURL()),
			mkLink('Scheduled jobs', 'time', r.scheduledJobsURL()),
			mkLink('Metadata backup', 'cloud-upload', r.metadataBackupURL({ view: '' })),
			mkLink('Users', 'user', r.usersURL()),
			mkLink('Metrics', 'stats', r.metricsURL()),
			mkLink('Logs', 'list-alt', r.logsURL()),
			mkLink('Servers', 'th-large', r.nodesURL()),
			mkLink('Replication policies', 'retweet', r.replicationPoliciesURL()),
			mkLink('Content metadata', 'book', r.contentMetadataURL()),
			mkLink('FUSE server & network folders', 'folder-open', r.fuseServerURL()),
		];

		return (
			<AppDefaultLayout
				title={this.props.title}
				breadcrumbs={[
					{
						url: r.serverInfoURL(),
						title: 'Admin',
					},
					...this.props.breadcrumbs,
				]}
				children={
					<div className="row">
						<div className="col-md-3">
							<Panel heading="Admin">
								<ul className="nav nav-pills nav-stacked">
									{settingsLinks.map(renderNavLink)}
								</ul>
							</Panel>
						</div>
						<div className="col-md-9">{this.props.children}</div>
					</div>
				}
			/>
		);
	}
}

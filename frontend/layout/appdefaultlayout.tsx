import BookHalf from 'bootstrap-icons/icons/book-half.svg';
import Folder2Open from 'bootstrap-icons/icons/folder2-open.svg';
import GearFill from 'bootstrap-icons/icons/gear-fill.svg';
import Search from 'bootstrap-icons/icons/search.svg';
import { getCurrentLocation } from 'f61ui/browserutils';
import { Breadcrumb } from 'f61ui/component/breadcrumbtrail';
import { NavLink } from 'f61ui/component/navigation';
import { globalConfig } from 'f61ui/globalconfig';
import { DefaultLayout } from 'f61ui/layout/defaultlayout';
import {
	browseURL,
	gettingStartedURL,
	searchURL,
	serverInfoURL,
} from 'generated/frontend_uiroutes';
import { RootFolderId } from 'generated/stoserver/stoservertypes_types';
import { version } from 'generated/version';
import * as React from 'react';

interface AppDefaultLayoutProps {
	title: string;
	titleElem?: React.ReactNode;
	breadcrumbs: Breadcrumb[];
	children: React.ReactNode;
}

// app's default layout uses the default layout with props that are common to the whole app
export class AppDefaultLayout extends React.Component<AppDefaultLayoutProps, {}> {
	render() {
		const currLoc = getCurrentLocation();

		function mkLink(title: string, icon: React.ReactNode, url: string): NavLink {
			return {
				title,
				icon,
				url,
				active: url === currLoc,
			};
		}

		const navLinks: NavLink[] = [
			mkLink('Browse', <Folder2Open />, browseURL({ dir: RootFolderId })),
			mkLink('Search', <Search />, searchURL({ q: '' })),
			mkLink('Help', <BookHalf />, gettingStartedURL({ section: 'welcome' })),
			mkLink('Admin', <GearFill />, serverInfoURL()),
		];

		const appName = 'Varasto';

		return (
			<DefaultLayout
				appName={appName}
				appHomepage="https://function61.com/varasto"
				navLinks={navLinks}
				logoNode={
					<img
						src={globalConfig().assetsDir + '/../logo.svg'}
						title={appName}
						style={{ height: '40px' }}
					/>
				}
				logoClickUrl={browseURL({ dir: RootFolderId })}
				breadcrumbs={this.props.breadcrumbs.concat({
					title: this.props.titleElem || this.props.title,
				})}
				content={this.props.children}
				version={version}
				pageTitle={this.props.title}
			/>
		);
	}
}
